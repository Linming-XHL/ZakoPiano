using System;
using System.Collections.Generic;
using System.Linq;
using UnityEditor;
using UnityEditor.Animations;
using UnityEngine;
using VRC.SDK3.Avatars.Components;
using VRC.SDKBase;

namespace ZakoPiano
{
    internal static class PianoAudio
    {
        private static readonly int[] Semitones = { 0, 2, 4, 5, 7, 9, 11 };

        internal static AudioClip[] LoadSamples()
        {
            string[] matches = AssetDatabase.FindAssets("PianoSample1 t:AudioClip");
            string first = matches.Select(AssetDatabase.GUIDToAssetPath)
                .FirstOrDefault(path => path.EndsWith("/Samples/PianoSample1.wav", StringComparison.Ordinal));
            if (first == null)
                throw new InvalidOperationException("The ZakoPiano audio files are missing. Reimport the complete package.");
            var clips = new AudioClip[7];
            string directory = System.IO.Path.GetDirectoryName(first).Replace('\\', '/');
            for (int index = 0; index < clips.Length; index++)
            {
                clips[index] = AssetDatabase.LoadAssetAtPath<AudioClip>(directory + "/PianoSample" + (index + 1) + ".wav");
                if (!clips[index])
                    throw new InvalidOperationException("Missing ZakoPiano audio sample " + (index + 1));
            }
            return clips;
        }

        internal static void ConfigureSource(AudioSource source, VRCSpatialAudioSource spatial, AudioClip seed, float far)
        {
            source.clip = seed;
            source.playOnAwake = false;
            source.enabled = true;
            source.mute = false;
            source.volume = 1;
            source.spatialBlend = 1;
            source.spatialize = true;
            source.dopplerLevel = 0;
            source.minDistance = 1;
            source.maxDistance = far;
            spatial.EnableSpatialization = true;
            spatial.Gain = 6;
            spatial.Near = 1;
            spatial.Far = far;
            spatial.UseAudioSourceVolumeCurve = false;
        }

        internal static void ConfigureBehaviour(VRCAnimatorPlayAudio audio, string path,
            AudioClip[] samples, int strike)
        {
            // VRChat resolves the source from its avatar-relative path at runtime.
            audio.SourcePath = path;
            audio.PlayOnEnter = strike != 0;
            audio.StopOnEnter = true;
            audio.PlayOnExit = false;
            audio.StopOnExit = false;
            audio.DelayInSeconds = 0;
            if (strike == 0)
            {
                // SDK validation enumerates Clips even when this state only stops audio.
                audio.Clips = Array.Empty<AudioClip>();
                audio.ClipsApplySettings = VRC_AnimatorPlayAudio.ApplySettings.NeverApply;
                audio.PitchApplySettings = VRC_AnimatorPlayAudio.ApplySettings.NeverApply;
                audio.VolumeApplySettings = VRC_AnimatorPlayAudio.ApplySettings.NeverApply;
                audio.LoopApplySettings = VRC_AnimatorPlayAudio.ApplySettings.NeverApply;
                return;
            }

            int note = (strike - 1) % 21;
            audio.Clips = new[] { samples[note / 3] };
            float pitch = Mathf.Pow(2, (Midi(note) - Midi(note / 3 * 3 + 1)) / 12f);
            audio.Pitch = new Vector2(pitch, pitch);
            audio.Volume = Vector2.one * 0.8f;
            audio.Loop = false;
            audio.PlaybackOrder = VRC_AnimatorPlayAudio.Order.Random;
            audio.ClipsApplySettings = VRC_AnimatorPlayAudio.ApplySettings.AlwaysApply;
            audio.PitchApplySettings = VRC_AnimatorPlayAudio.ApplySettings.AlwaysApply;
            audio.VolumeApplySettings = VRC_AnimatorPlayAudio.ApplySettings.AlwaysApply;
            audio.LoopApplySettings = VRC_AnimatorPlayAudio.ApplySettings.AlwaysApply;
        }

        private static int Midi(int note) => 48 + note / 7 * 12 + Semitones[note % 7];

        internal static void Repair(AnimatorController fx, Transform rig, float? far)
        {
            var samples = LoadSamples();
            var voices = new List<(AudioSource source, VRCSpatialAudioSource spatial, VRCAnimatorPlayAudio[] states)>();
            for (int index = 1; index <= 4; index++)
            {
                string name = "Voice" + index;
                var node = rig.Find(name);
                var source = node ? node.GetComponent<AudioSource>() : null;
                var spatial = node ? node.GetComponent<VRCSpatialAudioSource>() : null;
                var machine = fx.layers.FirstOrDefault(layer => layer.name == "ZakoPiano Voice " + index)?.stateMachine;
                if (!source || !spatial || !machine)
                    throw new InvalidOperationException("Missing generated ZakoPiano voice " + index + ".");
                var behaviours = new VRCAnimatorPlayAudio[43];
                for (int strike = 0; strike < behaviours.Length; strike++)
                {
                    string stateName = strike == 0 ? "Silent" : "Strike " + strike;
                    var state = machine.states.FirstOrDefault(child => child.state && child.state.name == stateName).state;
                    var audio = state ? state.behaviours.OfType<VRCAnimatorPlayAudio>().FirstOrDefault() : null;
                    if (!audio)
                        throw new InvalidOperationException("Missing ZakoPiano state " + name + " / " + stateName + ".");
                    behaviours[strike] = audio;
                }
                voices.Add((source, spatial, behaviours));
            }

            var avatar = rig.GetComponentInParent<VRCAvatarDescriptor>(true).transform;
            foreach (var voice in voices)
            {
                Undo.RecordObjects(new UnityEngine.Object[] { voice.source, voice.spatial }, "Repair ZakoPiano source");
                ConfigureSource(voice.source, voice.spatial, samples[0], far ?? voice.spatial.Far);
                PrefabUtility.RecordPrefabInstancePropertyModifications(voice.source);
                PrefabUtility.RecordPrefabInstancePropertyModifications(voice.spatial);
                string path = AnimationUtility.CalculateTransformPath(voice.source.transform, avatar);
                for (int index = 0; index < voice.states.Length; index++)
                {
                    var audio = voice.states[index];
                    Undo.RecordObject(audio, "Repair ZakoPiano playback");
                    ConfigureBehaviour(audio, path, samples, index);
                    EditorUtility.SetDirty(audio);
                }
            }
            EditorUtility.SetDirty(fx);
        }
    }
}
