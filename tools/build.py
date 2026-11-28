#!/usr/bin/env python3
"""Build the Unity import package and standalone companions from the same checkout."""

import argparse
from concurrent.futures import ThreadPoolExecutor
import gzip
import hashlib
import io
import math
import os
from pathlib import Path
import struct
import subprocess
import tarfile
import tempfile
import plistlib
import sys
import wave
import zipfile

ROOT = Path(__file__).resolve().parents[1]
TARGETS = ("windows-amd64", "windows-arm64", "linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64")
NOTES = (50, 55, 60, 65, 71, 76, 81)  # D3 G3 C4 F4 B4 E5 A5
RATE = 24000


def piano_sample(midi):
    frequency = 440 * 2 ** ((midi - 69) / 12)
    partials = []
    for index, amplitude in enumerate((1, 0.40, 0.26, 0.13, 0.07, 0.045), start=1):
        partial_frequency = frequency * index * math.sqrt(1 + 0.00017 * index * index)
        if partial_frequency < RATE / 2:
            partials.append((math.tau * partial_frequency, amplitude, 1.7 + index * 0.83))
    frame_count = round(RATE * 1.75)
    frames = bytearray(frame_count * 2)
    for index in range(frame_count):
        time = index / RATE
        attack = min(1, time / 0.004)
        release = min(1, (1.75 - time) / 0.12)
        dry = sum(
            amplitude * math.cos(omega * time) * math.exp(-decay * time)
            for omega, amplitude, decay in partials
        )
        detuned = math.cos(math.tau * frequency * 1.0013 * time) * math.exp(-2.2 * time) * 0.12
        sample = round(15000 * attack * release * (dry + detuned))
        struct.pack_into("<h", frames, index * 2, sample)
    output = io.BytesIO()
    with wave.open(output, "wb") as audio:
        audio.setparams((1, 2, RATE, frame_count, "NONE", "not compressed"))
        audio.writeframes(frames)
    return output.getvalue()


def guid(path):
    return hashlib.sha256(("ZakoPiano:unity:" + path).encode()).hexdigest()[:32]


def asset_meta(path, folder=False):
    base = "fileFormatVersion: 2\nguid: " + guid(path) + "\n"
    if folder:
        return base + "folderAsset: yes\nDefaultImporter:\n  externalObjects: {}\n"
    if path.endswith(".wav"):
        return base + """AudioImporter:
  externalObjects: {}
  serializedVersion: 7
  defaultSettings:
    serializedVersion: 2
    loadType: 1
    sampleRateSetting: 0
    sampleRateOverride: 24000
    compressionFormat: 1
    quality: 0.7
    conversionMode: 0
  platformSettingOverrides: {}
  forceToMono: 0
  normalize: 0
  preloadAudioData: 1
  loadInBackground: 0
  ambisonic: 0
  3D: 1
"""
    importer = "MonoImporter" if path.endswith(".cs") else "ShaderImporter"
    return base + importer + ":\n  externalObjects: {}\n"


def unity_package(destination):
    prefix = "Assets/ZakoPiano"
    folders = {prefix, prefix + "/Editor", prefix + "/Samples"}
    files = {
        f"{prefix}/{path.relative_to(ROOT / 'avatar').as_posix()}": path.read_bytes()
        for path in sorted((ROOT / "avatar").rglob("*"))
        if path.is_file() and path.suffix in (".cs", ".shader")
    }
    for i, note in enumerate(NOTES, start=1):
        files[f"{prefix}/Samples/PianoSample{i}.wav"] = piano_sample(note)

    def entry(archive, name, data):
        info = tarfile.TarInfo(name)
        info.size = len(data)
        info.mode = 0o644
        archive.addfile(info, io.BytesIO(data))

    with destination.open("wb") as raw:
        with gzip.GzipFile(fileobj=raw, mode="wb", mtime=0) as encoded:
            with tarfile.open(fileobj=encoded, mode="w") as archive:
                for path in sorted(folders | set(files)):
                    folder = path in folders
                    item = guid(path)
                    entry(archive, f"{item}/pathname", path.encode())
                    entry(archive, f"{item}/asset.meta", asset_meta(path, folder).encode())
                    if not folder:
                        entry(archive, f"{item}/asset", files[path])


def build_companion(destination, version, target):
    system, machine = target.split("-")
    label = {"windows": "Windows", "linux": "Linux", "darwin": "macOS"}[system]
    arch = {"amd64": "x64", "arm64": "arm64"}[machine]
    executable = "ZakoPiano.exe" if system == "windows" else "ZakoPiano"
    filename = f"ZakoPiano-{version}-{label}-{arch}"
    with tempfile.TemporaryDirectory() as temporary:
        binary = Path(temporary) / executable
        settings = {**os.environ, "GOOS": system, "GOARCH": machine, "CGO_ENABLED": "0"}
        linker = "-s -w"
        if system == "darwin":
            if sys.platform != "darwin":
                raise RuntimeError("The native macOS tray and event tap require macOS with Xcode CLT.")
            settings.update(CGO_ENABLED="1", CC="clang", MACOSX_DEPLOYMENT_TARGET="11.0")
        elif system == "windows":
            linker += " -H=windowsgui"
        subprocess.run(
            ["go", "build", "-trimpath", "-buildvcs=false", f"-ldflags={linker}", "-o", binary, "./companion"],
            cwd=ROOT, check=True, env=settings,
        )
        if system == "windows":
            with zipfile.ZipFile(destination / (filename + ".zip"), "w", zipfile.ZIP_DEFLATED) as archive:
                archive.write(binary, executable)
                archive.write(ROOT / "README.md", "README.md")
            return

        with tarfile.open(destination / (filename + ".tar.gz"), "w:gz") as archive:
            if system == "darwin":
                app = Path(temporary) / "ZakoPiano.app"
                contents = app / "Contents"
                macos = contents / "MacOS"
                macos.mkdir(parents=True)
                binary.rename(macos / executable)
                with (contents / "Info.plist").open("wb") as handle:
                    plistlib.dump({
                        "CFBundleExecutable": executable,
                        "CFBundleIdentifier": "io.github.linming-xhl.ZakoPiano",
                        "CFBundleInfoDictionaryVersion": "6.0",
                        "CFBundleName": "ZakoPiano",
                        "CFBundlePackageType": "APPL",
                        "CFBundleShortVersionString": version,
                        "CFBundleVersion": version,
                        "LSMinimumSystemVersion": "11.0",
                        "LSUIElement": True,
                        "NSHighResolutionCapable": True,
                    }, handle)
                subprocess.run(["codesign", "--force", "--sign", "-", app], check=True)
                archive.add(app, arcname=app.name)
            else:
                archive.add(binary, arcname=executable)
                archive.add(ROOT / "tools/70-zakopiano.rules", "70-zakopiano.rules")
            archive.add(ROOT / "README.md", "README.md")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--version", default="0.2.0")
    parser.add_argument("--output", type=Path, default=ROOT / "dist")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--avatar-only", action="store_true")
    mode.add_argument("--companion-only", action="store_true")
    parser.add_argument("--target", choices=TARGETS, action="append")
    options = parser.parse_args()
    options.output.mkdir(parents=True, exist_ok=True)
    package = options.output / f"ZakoPiano-{options.version}-Avatar.unitypackage"
    if not options.companion_only:
        unity_package(package)
    if not options.avatar_only:
        with ThreadPoolExecutor(max_workers=2) as pool:
            targets = options.target or TARGETS
            for _ in pool.map(lambda target: build_companion(options.output, options.version, target), targets):
                pass
    outputs = sorted(
        path for path in options.output.glob(f"ZakoPiano-{options.version}-*")
        if path.is_file()
    )
    (options.output / "SHA256SUMS.txt").write_text(
        "".join(f"{hashlib.sha256(path.read_bytes()).hexdigest()}  {path.name}\n" for path in outputs),
        encoding="ascii",
    )


if __name__ == "__main__":
    main()
