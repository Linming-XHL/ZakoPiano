using System.Collections.Generic;
using UnityEditor;
using UnityEngine;

namespace ZakoPiano
{
    internal static class PianoGeometry
    {
        internal const float KeyWidth = 0.023f;
        internal const float KeyLength = 0.115f;
        internal const int NoteCount = 21;

        internal static Vector3 Contact(int note, float height)
        {
            return new Vector3((note - 10) * KeyWidth, height, -0.014f);
        }

        internal static Transform Child(Transform parent, string name, Vector3 position)
        {
            var child = new GameObject(name).transform;
            child.SetParent(parent, false);
            child.localPosition = position;
            return child;
        }

        internal static void Build(Transform visual, Material material, string folder, out Transform[] keys)
        {
            var wood = new Color(0.19f, 0.10f, 0.085f);
            var trim = new Color(0.67f, 0.39f, 0.19f);
            var caseMesh = new MeshBuilder();
            float width = 21 * KeyWidth + 0.038f;
            caseMesh.Box(new Vector3(0, -0.025f, 0.016f), new Vector3(width, 0.036f, 0.168f), wood);
            caseMesh.Box(new Vector3(0, 0.001f, 0.078f), new Vector3(width, 0.031f, 0.043f), wood);
            caseMesh.Box(new Vector3(0, 0.017f, 0.063f), new Vector3(width, 0.004f, 0.012f), trim);
            for (int side = -1; side <= 1; side += 2)
                caseMesh.Box(new Vector3(side * (width / 2 - 0.009f), 0, 0.002f), new Vector3(0.016f, 0.028f, 0.152f), wood);
            Render(Child(visual, "Case", Vector3.zero), caseMesh.Save(folder + "/Case.asset"), material);

            var keyMesh = new MeshBuilder();
            var bindPoses = new Matrix4x4[NoteCount];
            var weights = new BoneWeight[24 * NoteCount];
            keys = new Transform[NoteCount];
            for (int i = 0; i < NoteCount; i++)
            {
                float x = Contact(i, 0).x;
                keys[i] = Child(visual, "Key" + (i + 1), new Vector3(x, 0, KeyLength / 2));
                bindPoses[i] = keys[i].worldToLocalMatrix * visual.localToWorldMatrix;
                keyMesh.Box(new Vector3(x, -0.006f, 0), new Vector3(KeyWidth - 0.0016f, 0.012f, KeyLength),
                    new Color(0.96f, 0.93f, 0.84f));
                for (int vertex = 0; vertex < 24; vertex++)
                    weights[i * 24 + vertex] = new BoneWeight { boneIndex0 = i, weight0 = 1 };
            }

            var keyboard = Child(visual, "Keyboard", Vector3.zero).gameObject.AddComponent<SkinnedMeshRenderer>();
            var mesh = keyMesh.Create();
            mesh.bindposes = bindPoses;
            mesh.boneWeights = weights;
            AssetDatabase.CreateAsset(mesh, folder + "/Keyboard.asset");
            keyboard.sharedMesh = mesh;
            keyboard.sharedMaterial = material;
            keyboard.rootBone = visual;
            keyboard.bones = keys;
            keyboard.localBounds = new Bounds(Vector3.zero, new Vector3(width, 0.09f, 0.18f));

            var sign = Child(visual, "Local Escape Hint", new Vector3(0, 0.062f, 0.075f));
            sign.localRotation = Quaternion.Euler(35f, 0, 0);
            var lettering = new MeshBuilder();
            string[] glyphs = {
                "####/#.../###./#.../####", ".###/#.../.##./...#/###.", ".###/#.../#.../#.../.###",
                ".... /..../..../..../....", "####/.#../.#../.#../.#..", ".##./#..#/#..#/#..#/.##.",
                "...../..../..../..../....", ".###/#.../#.../#.../.###", "#.../#.../#.../#.../####",
                ".##./#..#/#..#/#..#/.##.", ".###/#.../.##./...#/###.", "####/#.../###./#.../####"
            };
            const float dot = 0.0032f;
            lettering.Box(new Vector3(0, 0, 0.002f), new Vector3(0.205f, 0.027f, 0.003f), wood);
            var gold = new Color(1f, 0.83f, 0.48f);
            for (int glyph = 0; glyph < glyphs.Length; glyph++)
            {
                string[] rows = glyphs[glyph].Split('/');
                for (int y = 0; y < rows.Length; y++)
                    for (int x = 0; x < rows[y].Length; x++)
                        if (rows[y][x] == '#')
                            lettering.Box(new Vector3(((glyph * 5 + x) - (glyphs.Length * 5 - 2) / 2f) * dot, (2 - y) * dot, 0), Vector3.one * (dot * 0.94f), gold);
            }
            Render(sign, lettering.Save(folder + "/Hint.asset"), material);
            sign.gameObject.SetActive(false);
        }

        private static void Render(Transform target, Mesh mesh, Material material)
        {
            target.gameObject.AddComponent<MeshFilter>().sharedMesh = mesh;
            target.gameObject.AddComponent<MeshRenderer>().sharedMaterial = material;
        }

        private sealed class MeshBuilder
        {
            private readonly List<Vector3> vertices = new List<Vector3>();
            private readonly List<Vector3> normals = new List<Vector3>();
            private readonly List<Color> colors = new List<Color>();
            private readonly List<int> triangles = new List<int>();

            internal void Box(Vector3 center, Vector3 size, Color color)
            {
                Vector3 h = size / 2;
                Face(center + Vector3.forward * h.z, Vector3.right * h.x, Vector3.up * h.y, Vector3.forward, color);
                Face(center + Vector3.back * h.z, Vector3.left * h.x, Vector3.up * h.y, Vector3.back, color);
                Face(center + Vector3.right * h.x, Vector3.back * h.z, Vector3.up * h.y, Vector3.right, color);
                Face(center + Vector3.left * h.x, Vector3.forward * h.z, Vector3.up * h.y, Vector3.left, color);
                Face(center + Vector3.up * h.y, Vector3.right * h.x, Vector3.back * h.z, Vector3.up, color);
                Face(center + Vector3.down * h.y, Vector3.right * h.x, Vector3.forward * h.z, Vector3.down, color);
            }

            private void Face(Vector3 center, Vector3 right, Vector3 up, Vector3 normal, Color color)
            {
                int start = vertices.Count;
                vertices.Add(center - right - up);
                vertices.Add(center + right - up);
                vertices.Add(center + right + up);
                vertices.Add(center - right + up);
                for (int i = 0; i < 4; i++)
                {
                    normals.Add(normal);
                    colors.Add(color);
                }
                triangles.AddRange(new[] { start, start + 1, start + 2, start, start + 2, start + 3 });
            }

            internal Mesh Create()
            {
                var mesh = new Mesh();
                mesh.SetVertices(vertices);
                mesh.SetNormals(normals);
                mesh.SetColors(colors);
                mesh.SetTriangles(triangles, 0);
                return mesh;
            }

            internal Mesh Save(string path)
            {
                var mesh = Create();
                AssetDatabase.CreateAsset(mesh, path);
                return mesh;
            }
        }
    }
}
