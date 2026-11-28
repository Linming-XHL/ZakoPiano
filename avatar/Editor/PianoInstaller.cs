using System;
using System.Collections.Generic;
using System.Linq;
using UnityEditor;
using UnityEditor.Animations;
using UnityEditor.SceneManagement;
using UnityEngine;
using VRC.SDK3.Avatars.Components;
using VRC.SDK3.Avatars.ScriptableObjects;
using VRC.SDKBase;

namespace ZakoPiano
{
    internal sealed class PianoInstaller : EditorWindow
    {
        private const string Prefix = "ZakoPiano/";
        private const string Enabled = Prefix + "Enabled";
        private const string RigName = "ZakoPiano";
        private const string NeutralMarkerName = "Animator Neutral";
        private const string OutputRoot = "Assets/ZakoPianoGenerated";
        private const string SdkAction = "Packages/com.vrchat.avatars/Samples/AV3 Demo Assets/Animation/Controllers/vrc_AvatarV3ActionLayer.controller";

        private VRCAvatarDescriptor descriptor;
        private Vector3 position;
        private Vector3 leftOffset;
        private Vector3 rightOffset;
        private float scale = 1;
        private float far = 12;
        private bool preview = true;

        [MenuItem("Tools/ZakoPiano/Install on Avatar")]
        private static void Open()
        {
            var window = GetWindow<PianoInstaller>("ZakoPiano");
            var selected = Selection.activeGameObject;
            if (selected && selected.GetComponentInParent<VRCAvatarDescriptor>())
            {
                window.descriptor = selected.GetComponentInParent<VRCAvatarDescriptor>();
                window.LoadPlacement();
            }
            window.Show();
        }

        [MenuItem("Tools/ZakoPiano/Repair Installed Avatar")]
        private static void RepairSelectedAvatar()
        {
            var selected = Selection.activeGameObject;
            var avatar = selected ? selected.GetComponentInParent<VRCAvatarDescriptor>(true) : null;
            try
            {
                var rig = avatar && !EditorUtility.IsPersistent(avatar) ? avatar.transform.Find(RigName) : null;
                if (!rig)
                    throw new InvalidOperationException("Select an Avatar with ZakoPiano installed.");
                var fx = GeneratedController(avatar, VRCAvatarDescriptor.AnimLayerType.FX);
                var neutral = FindNeutralClip(fx);
                PianoAudio.Repair(fx, rig, null);
                PopulateNeutralClip(rig, neutral, true);
                AssetDatabase.SaveAssets();
                EditorSceneManager.MarkSceneDirty(avatar.gameObject.scene);
                EditorUtility.DisplayDialog("ZakoPiano", "Audio and neutral animation settings were repaired. Save the scene and build the Avatar again.", "OK");
            }
            catch (Exception error)
            {
                Debug.LogException(error);
                EditorUtility.DisplayDialog("ZakoPiano", error.Message, "OK");
            }
        }

        private static AnimatorController GeneratedController(VRCAvatarDescriptor avatar, VRCAvatarDescriptor.AnimLayerType type)
        {
            var controller = avatar.baseAnimationLayers?.FirstOrDefault(layer => layer.type == type)
                .animatorController as AnimatorController;
            if (!controller || !AssetDatabase.GetAssetPath(controller).StartsWith(OutputRoot + "/", StringComparison.Ordinal))
                throw new InvalidOperationException("The Avatar must use its generated ZakoPiano " + type + " controller.");
            return controller;
        }

        private void OnEnable() => SceneView.duringSceneGui += DrawPreview;
        private void OnDisable()
        {
            SceneView.duringSceneGui -= DrawPreview;
            SceneView.RepaintAll();
        }

        private void OnGUI()
        {
            EditorGUI.BeginChangeCheck();
            descriptor = (VRCAvatarDescriptor)EditorGUILayout.ObjectField("Scene Avatar", descriptor, typeof(VRCAvatarDescriptor), true);
            if (EditorGUI.EndChangeCheck())
                LoadPlacement();

            EditorGUI.BeginChangeCheck();
            position = EditorGUILayout.Vector3Field("Keyboard position (local)", position);
            scale = Mathf.Max(0.01f, EditorGUILayout.FloatField("Keyboard scale", scale));
            leftOffset = EditorGUILayout.Vector3Field("Left finger contact offset", leftOffset);
            rightOffset = EditorGUILayout.Vector3Field("Right finger contact offset", rightOffset);
            far = EditorGUILayout.Slider("Audible range (m)", far, 2f, 40f);
            preview = EditorGUILayout.Toggle("Scene guide", preview);
            if (EditorGUI.EndChangeCheck())
                SceneView.RepaintAll();

            var existing = descriptor ? descriptor.transform.Find(RigName) : null;
            EditorGUILayout.HelpBox(existing
                ? "Fit to Avatar loads the revised placement. The Scene guide shows the proposed position. Update Installed Piano applies it and regenerates the hand poses."
                : "Select a scene instance of a Humanoid Avatar. Fit and inspect the guide in Scene view before installing.", MessageType.Info);
            using (new EditorGUI.DisabledScope(!descriptor || EditorApplication.isPlayingOrWillChangePlaymode))
            {
                if (GUILayout.Button("Fit to Avatar"))
                    Fit();
                if (GUILayout.Button(existing ? "Update Installed Piano" : "Install ZakoPiano"))
                {
                    try
                    {
                        float error = existing ? UpdatePlacement(existing) : Install();
                        string result = "Save the scene and run Unity / VRChat Build & Test.";
                        if (error > 0.016f)
                            result += "\n\nSome contact points were outside the calculated arm reach. Check the animation and adjust the keyboard position or scale.";
                        EditorUtility.DisplayDialog("ZakoPiano", result, "OK");
                    }
                    catch (Exception error)
                    {
                        Debug.LogException(error);
                        EditorUtility.DisplayDialog("ZakoPiano", error.Message, "OK");
                    }
                }
            }
        }

        private void LoadPlacement()
        {
            var rig = descriptor ? descriptor.transform.Find(RigName) : null;
            if (!rig)
            {
                Fit();
                return;
            }
            position = rig.localPosition;
            scale = rig.localScale.x;
            leftOffset = rightOffset = Vector3.zero;
            var spatial = rig.GetComponentInChildren<VRCSpatialAudioSource>(true);
            if (spatial)
                far = spatial.Far;
            SceneView.RepaintAll();
            Repaint();
        }

        private void Fit()
        {
            if (!descriptor)
                return;
            var animator = descriptor.GetComponent<Animator>();
            if (!animator || !animator.isHuman)
                return;
            var hips = animator.GetBoneTransform(HumanBodyBones.Hips);
            var head = animator.GetBoneTransform(HumanBodyBones.Head);
            if (!hips || !head)
                return;
            Vector3 localHip = descriptor.transform.InverseTransformPoint(hips.position);
            Vector3 localHead = descriptor.transform.InverseTransformPoint(head.position);
            scale = Mathf.Max(0.05f, (localHead.y - localHip.y) / 0.61f);
            position = new Vector3((localHip.x + localHead.x) * 0.5f, localHip.y + 0.11f * scale,
                localHip.z + 0.45f * scale);
            leftOffset = rightOffset = Vector3.zero;
            SceneView.RepaintAll();
            Repaint();
        }

        private void DrawPreview(SceneView view)
        {
            if (!preview || !descriptor || !descriptor.gameObject.scene.IsValid())
                return;
            var rig = descriptor.transform.Find(RigName);
            var rotation = rig ? rig.localRotation : Quaternion.identity;
            using (new Handles.DrawingScope(new Color(1f, 0.72f, 0.36f),
                descriptor.transform.localToWorldMatrix * Matrix4x4.TRS(position, rotation, Vector3.one * scale)))
            {
                Handles.DrawWireCube(new Vector3(0, -0.025f, 0.016f), new Vector3(0.521f, 0.036f, 0.168f));
                for (int n = 0; n < PianoGeometry.NoteCount; n++)
                {
                    Vector3 contact = PianoGeometry.Contact(n, 0);
                    Handles.DrawWireCube(new Vector3(contact.x, -0.006f, 0), new Vector3(0.021f, 0.012f, 0.115f));
                    Handles.DrawWireDisc(contact + (n < 10 ? leftOffset : rightOffset), Vector3.up, 0.005f);
                }
            }
        }

        private float UpdatePlacement(Transform rig)
        {
            if (!descriptor.gameObject.scene.IsValid() || EditorUtility.IsPersistent(descriptor))
                throw new InvalidOperationException("Select a scene Avatar instance.");
            var model = descriptor.GetComponent<Animator>();
            if (!model || !model.avatar || !model.avatar.isValid || !model.isHuman)
                throw new InvalidOperationException("The Avatar requires a valid Humanoid rig.");
            var fx = GeneratedController(descriptor, VRCAvatarDescriptor.AnimLayerType.FX);
            var action = GeneratedController(descriptor, VRCAvatarDescriptor.AnimLayerType.Action);
            var neutral = FindNeutralClip(fx);
            var copy = Instantiate(descriptor.gameObject, descriptor.transform.parent);
            var updates = new List<(AnimationClip target, AnimationClip replacement)>();
            Undo.IncrementCurrentGroup();
            int undoGroup = Undo.GetCurrentGroup();
            Undo.SetCurrentGroupName("Update ZakoPiano");
            try
            {
                copy.hideFlags = HideFlags.HideAndDontSave;
                var animator = copy.GetComponent<Animator>();
                animator.runtimeAnimatorController = null;
                animator.Rebind();
                var piano = PianoGeometry.Child(copy.transform, "ZakoPiano placement preview", position);
                piano.localRotation = rig.localRotation;
                piano.localScale = Vector3.one * scale;
                float result = BuildHands(action, null, animator, piano, null, updates);

                PianoAudio.Repair(fx, rig, far);
                PopulateNeutralClip(rig, neutral, true);
                foreach (var update in updates)
                {
                    Undo.RecordObject(update.target, "Rebake ZakoPiano hand pose");
                    update.replacement.name = update.target.name;
                    EditorUtility.CopySerialized(update.replacement, update.target);
                    EditorUtility.SetDirty(update.target);
                }
                Undo.RecordObject(rig, "Move ZakoPiano");
                rig.localPosition = position;
                rig.localScale = Vector3.one * scale;
                PrefabUtility.RecordPrefabInstancePropertyModifications(rig);
                EditorSceneManager.MarkSceneDirty(descriptor.gameObject.scene);
                AssetDatabase.SaveAssets();
                Undo.CollapseUndoOperations(undoGroup);
                return result;
            }
            catch
            {
                Undo.RevertAllDownToGroup(undoGroup);
                throw;
            }
            finally
            {
                foreach (var update in updates)
                    DestroyImmediate(update.replacement);
                DestroyImmediate(copy);
            }
        }

        private float Install()
        {
            if (!descriptor.gameObject.scene.IsValid() || EditorUtility.IsPersistent(descriptor))
                throw new InvalidOperationException("Select a scene Avatar instance.");
            var animator = descriptor.GetComponent<Animator>();
            if (!animator || !animator.avatar || !animator.avatar.isValid || !animator.isHuman)
                throw new InvalidOperationException("The Avatar requires a valid Humanoid rig.");
            if (descriptor.transform.Find(RigName))
                throw new InvalidOperationException("This Avatar already has a ZakoPiano object. Use an unmodified copy to reinstall.");

            var shader = Shader.Find("ZakoPiano/Vertex Color");
            if (!shader)
                throw new InvalidOperationException("Reimport the ZakoPiano shader before installing.");
            var menu = descriptor.expressionsMenu ? Instantiate(descriptor.expressionsMenu) : CreateInstance<VRCExpressionsMenu>();
            menu.controls = menu.controls ?? new List<VRCExpressionsMenu.Control>();
            var parameters = descriptor.expressionParameters ? Instantiate(descriptor.expressionParameters) : CreateInstance<VRCExpressionParameters>();
            string folder = null;
            Transform rig = null;
            Animator poseAnimator = null;
            try
            {
                ConfigureExpressions(menu, parameters, descriptor.expressionsMenu == null);
                if (!AssetDatabase.IsValidFolder(OutputRoot))
                    AssetDatabase.CreateFolder("Assets", "ZakoPianoGenerated");
                string unique = AssetDatabase.GenerateUniqueAssetPath(OutputRoot + "/Piano");
                folder = AssetDatabase.GUIDToAssetPath(AssetDatabase.CreateFolder(OutputRoot, System.IO.Path.GetFileName(unique)));
                if (string.IsNullOrEmpty(folder))
                    throw new InvalidOperationException("Could not create the generated asset folder.");

                AssetDatabase.CreateAsset(menu, folder + "/Menu.asset");
                AssetDatabase.CreateAsset(parameters, folder + "/Parameters.asset");

                var layers = (VRCAvatarDescriptor.CustomAnimLayer[])descriptor.baseAnimationLayers.Clone();
                int fxIndex = Array.FindIndex(layers, layer => layer.type == VRCAvatarDescriptor.AnimLayerType.FX);
                int actionIndex = Array.FindIndex(layers, layer => layer.type == VRCAvatarDescriptor.AnimLayerType.Action);
                if (fxIndex < 0 || actionIndex < 0)
                    throw new InvalidOperationException("The Avatar Descriptor must have FX and Action playable layer entries.");
                var fx = CopyController(layers[fxIndex], folder + "/FX.controller", null);
                var action = CopyController(layers[actionIndex], folder + "/Action.controller", SdkAction);
                foreach (var parameter in parameters.parameters.Where(p => p.name.StartsWith(Prefix, StringComparison.Ordinal)))
                    fx.AddParameter(parameter.name, parameter.valueType == VRCExpressionParameters.ValueType.Bool
                        ? AnimatorControllerParameterType.Bool : AnimatorControllerParameterType.Int);
                if (!fx.parameters.Any(p => p.name == "IsLocal"))
                    fx.AddParameter("IsLocal", AnimatorControllerParameterType.Bool);
                action.AddParameter(Enabled, AnimatorControllerParameterType.Bool);
                for (int hand = 1; hand <= 2; hand++)
                    action.AddParameter(Prefix + "Hand" + hand, AnimatorControllerParameterType.Int);

                // Bake on a hidden copy so the author's Avatar pose stays untouched.
                var copy = Instantiate(descriptor.gameObject, descriptor.transform.parent);
                copy.name = "ZakoPiano temporary pose";
                copy.hideFlags = HideFlags.HideAndDontSave;
                poseAnimator = copy.GetComponent<Animator>();
                poseAnimator.runtimeAnimatorController = null;
                poseAnimator.Rebind();

                rig = PianoGeometry.Child(descriptor.transform, RigName, position);
                rig.localScale = Vector3.one * scale;
                var material = new Material(shader);
                AssetDatabase.CreateAsset(material, folder + "/Piano.mat");
                var visual = PianoGeometry.Child(rig, "Visual", Vector3.zero);
                PianoGeometry.Build(visual, material, folder, out var keys);
                visual.gameObject.SetActive(true);
                var neutral = SaveClip(folder, "Empty", new AnimationClip { frameRate = 60 });
                PopulateNeutralClip(rig, neutral, false);
                BuildMode(fx, folder, visual);
                BuildKeys(fx, folder, keys);
                BuildAudio(fx, rig, neutral);
                var posePiano = PianoGeometry.Child(copy.transform, "Target", position);
                posePiano.localScale = Vector3.one * scale;
                float maxError = BuildHands(action, folder, poseAnimator, posePiano, neutral);
                visual.gameObject.SetActive(false);

                layers[fxIndex].isDefault = false;
                layers[fxIndex].animatorController = fx;
                layers[actionIndex].isDefault = false;
                layers[actionIndex].animatorController = action;
                Undo.RegisterCreatedObjectUndo(rig.gameObject, "Install ZakoPiano");
                Undo.RecordObject(descriptor, "Install ZakoPiano");
                descriptor.customizeAnimationLayers = true;
                descriptor.customExpressions = true;
                descriptor.baseAnimationLayers = layers;
                descriptor.expressionsMenu = menu;
                descriptor.expressionParameters = parameters;
                PrefabUtility.RecordPrefabInstancePropertyModifications(descriptor);
                EditorUtility.SetDirty(descriptor);
                EditorSceneManager.MarkSceneDirty(descriptor.gameObject.scene);
                AssetDatabase.SaveAssets();
                return maxError;
            }
            catch
            {
                if (rig)
                    DestroyImmediate(rig.gameObject);
                if (!string.IsNullOrEmpty(folder))
                    AssetDatabase.DeleteAsset(folder);
                if (menu && !EditorUtility.IsPersistent(menu))
                    DestroyImmediate(menu);
                if (parameters && !EditorUtility.IsPersistent(parameters))
                    DestroyImmediate(parameters);
                throw;
            }
            finally
            {
                if (poseAnimator)
                    DestroyImmediate(poseAnimator.gameObject);
            }
        }

        private static void ConfigureExpressions(VRCExpressionsMenu menu, VRCExpressionParameters parameters, bool newMenu)
        {
            if (menu.controls.Count >= 8)
                throw new InvalidOperationException("The root Expressions Menu is full. Move a control to a submenu to free one slot.");
            var entries = new List<VRCExpressionParameters.Parameter>(parameters.parameters ?? Array.Empty<VRCExpressionParameters.Parameter>());
            if (entries.Any(p => p != null && p.name != null && p.name.StartsWith(Prefix, StringComparison.Ordinal)))
                throw new InvalidOperationException("The Avatar already uses ZakoPiano expression parameters.");
            if (newMenu && entries.All(p => p == null || p.name != "VRCEmote"))
                entries.Add(new VRCExpressionParameters.Parameter { name = "VRCEmote", valueType = VRCExpressionParameters.ValueType.Int, networkSynced = true });
            entries.RemoveAll(p => p == null || string.IsNullOrWhiteSpace(p.name));
            AddParameter(entries, "Enabled", VRCExpressionParameters.ValueType.Bool);
            for (int n = 1; n <= PianoGeometry.NoteCount; n++)
                AddParameter(entries, "Key" + n, VRCExpressionParameters.ValueType.Bool);
            for (int hand = 1; hand <= 2; hand++)
                AddParameter(entries, "Hand" + hand, VRCExpressionParameters.ValueType.Int);
            for (int voice = 1; voice <= 4; voice++)
                AddParameter(entries, "Voice" + voice, VRCExpressionParameters.ValueType.Int);
            parameters.parameters = entries.ToArray();
            if (entries.Count > VRCExpressionParameters.MAX_PARAMETER_COUNT)
                throw new InvalidOperationException("The Avatar would exceed the SDK total expression parameter count.");
            if (parameters.CalcTotalCost() > VRCExpressionParameters.MAX_PARAMETER_COST)
                throw new InvalidOperationException("The Avatar needs 70 free synchronized parameter bits for ZakoPiano.");
            menu.controls.Add(new VRCExpressionsMenu.Control
            {
                name = "ZakoPiano", type = VRCExpressionsMenu.Control.ControlType.Toggle,
                parameter = new VRCExpressionsMenu.Control.Parameter { name = Enabled }, value = 1
            });
        }

        private static void AddParameter(List<VRCExpressionParameters.Parameter> entries, string name, VRCExpressionParameters.ValueType type)
        {
            entries.Add(new VRCExpressionParameters.Parameter
            {
                name = Prefix + name, networkSynced = true, saved = false, defaultValue = 0, valueType = type
            });
        }

        private AnimatorController CopyController(VRCAvatarDescriptor.CustomAnimLayer layer, string path, string fallback)
        {
            var current = descriptor.customizeAnimationLayers && !layer.isDefault ? layer.animatorController : null;
            if (current && !(current is AnimatorController))
                throw new InvalidOperationException("Replace AnimatorOverrideControllers with editable AnimatorControllers first.");
            string original = current ? AssetDatabase.GetAssetPath(current) : fallback;
            if (!string.IsNullOrEmpty(original) && AssetDatabase.LoadAssetAtPath<AnimatorController>(original))
            {
                if (!AssetDatabase.CopyAsset(original, path))
                    throw new InvalidOperationException("Could not copy animator controller " + original);
                var controller = AssetDatabase.LoadAssetAtPath<AnimatorController>(path);
                if (controller.parameters.Any(p => p.name.StartsWith(Prefix, StringComparison.Ordinal)))
                    throw new InvalidOperationException("An existing animator already uses the ZakoPiano parameter prefix.");
                return controller;
            }
            return AnimatorController.CreateAnimatorControllerAtPath(path);
        }

        private static AnimatorStateMachine AddLayer(AnimatorController controller, string name, AvatarMask mask = null)
        {
            controller.AddLayer("ZakoPiano " + name);
            var layers = controller.layers;
            int index = layers.Length - 1;
            layers[index].defaultWeight = 1;
            layers[index].avatarMask = mask;
            controller.layers = layers;
            return layers[index].stateMachine;
        }

        private static AnimatorState State(AnimatorStateMachine machine, string name, AnimationClip motion)
        {
            AnimatorState state = machine.AddState(name);
            state.motion = motion;
            state.writeDefaultValues = false;
            return state;
        }

        private static void Connect(AnimatorStateTransition transition, AnimatorConditionMode mode, string parameter, int value = 0, float duration = 0)
        {
            transition.hasExitTime = false;
            transition.hasFixedDuration = true;
            transition.duration = duration;
            transition.canTransitionToSelf = false;
            transition.AddCondition(mode, value, parameter);
        }

        private static AnimationClip SaveClip(string folder, string name, AnimationClip clip)
        {
            AssetDatabase.CreateAsset(clip, folder + "/" + name + ".anim");
            return clip;
        }

        private static AnimationClip FindNeutralClip(AnimatorController fx)
        {
            string path = AssetDatabase.GetAssetPath(fx);
            string folder = path.Substring(0, path.LastIndexOf('/'));
            var clip = AssetDatabase.LoadAssetAtPath<AnimationClip>(folder + "/Empty.anim");
            if (!clip)
                throw new InvalidOperationException("The generated ZakoPiano neutral clip is missing from the FX controller folder.");
            return clip;
        }

        private static void PopulateNeutralClip(Transform rig, AnimationClip clip, bool recordUndo)
        {
            if (!clip.empty)
                return;
            var marker = rig.Find(NeutralMarkerName);
            if (!marker)
            {
                marker = PianoGeometry.Child(rig, NeutralMarkerName, Vector3.zero);
                if (recordUndo)
                    Undo.RegisterCreatedObjectUndo(marker.gameObject, "Add ZakoPiano neutral target");
            }
            if (recordUndo)
                Undo.RecordObject(clip, "Repair ZakoPiano neutral animation");
            // Bind a real curve without changing a render, joint or audio property.
            var binding = EditorCurveBinding.FloatCurve(Path(marker), typeof(Transform), "m_LocalPosition.y");
            AnimationUtility.SetEditorCurve(clip, binding, AnimationCurve.Constant(0, 1f / 60, 0));
            EditorUtility.SetDirty(clip);
        }

        private static AnimationClip Constant(string folder, string name, string path, Type target, string property, float value)
        {
            var clip = new AnimationClip { frameRate = 60 };
            AnimationUtility.SetEditorCurve(clip, EditorCurveBinding.FloatCurve(path, target, property),
                AnimationCurve.Constant(0, 1f / 60, value));
            return SaveClip(folder, name, clip);
        }

        private static string Path(Transform objectTransform) => AnimationUtility.CalculateTransformPath(objectTransform,
            objectTransform.GetComponentInParent<VRCAvatarDescriptor>(true).transform);

        private static void BuildMode(AnimatorController fx, string folder, Transform visual)
        {
            var mode = AddLayer(fx, "Mode");
            var hidden = Constant(folder, "Hidden", Path(visual), typeof(GameObject), "m_IsActive", 0);
            var shown = Constant(folder, "Shown", Path(visual), typeof(GameObject), "m_IsActive", 1);
            var start = State(mode, "Idle", hidden);
            var play = State(mode, "Perform", shown);
            var stop = State(mode, "Restore", hidden);
            mode.defaultState = start;
            Connect(start.AddTransition(play), AnimatorConditionMode.If, Enabled);
            Connect(play.AddTransition(stop), AnimatorConditionMode.IfNot, Enabled);
            Connect(stop.AddTransition(play), AnimatorConditionMode.If, Enabled);
            SetPerformanceMode(play, true);
            SetPerformanceMode(stop, false);

            var hint = AddLayer(fx, "Local Hint");
            string sign = Path(visual.Find("Local Escape Hint"));
            var off = State(hint, "Hidden", Constant(folder, "HintOff", sign, typeof(GameObject), "m_IsActive", 0));
            var on = State(hint, "Show hint", Constant(folder, "HintOn", sign, typeof(GameObject), "m_IsActive", 1));
            var show = off.AddTransition(on);
            Connect(show, AnimatorConditionMode.If, Enabled);
            show.AddCondition(AnimatorConditionMode.If, 0, "IsLocal");
            Connect(on.AddTransition(off), AnimatorConditionMode.IfNot, Enabled);
        }

        private static void SetPerformanceMode(AnimatorState state, bool enter)
        {
            var tracking = state.AddStateMachineBehaviour<VRCAnimatorTrackingControl>();
            var control = enter ? VRC_AnimatorTrackingControl.TrackingType.Animation : VRC_AnimatorTrackingControl.TrackingType.Tracking;
            tracking.trackingLeftHand = tracking.trackingRightHand = control;
            tracking.trackingLeftFingers = tracking.trackingRightFingers = control;
            var action = state.AddStateMachineBehaviour<VRCPlayableLayerControl>();
            action.layer = VRC_PlayableLayerControl.BlendableLayer.Action;
            action.goalWeight = enter ? 1 : 0;
            action.blendDuration = 0.1f;
        }

        private static void BuildKeys(AnimatorController fx, string folder, Transform[] keys)
        {
            for (int n = 0; n < keys.Length; n++)
            {
                string parameter = Prefix + "Key" + (n + 1);
                var machine = AddLayer(fx, "Key " + (n + 1));
                var open = State(machine, "Up", Constant(folder, "Up" + n, Path(keys[n]), typeof(Transform), "localEulerAnglesRaw.x", 0));
                var closed = State(machine, "Down", Constant(folder, "Down" + n, Path(keys[n]), typeof(Transform), "localEulerAnglesRaw.x", -4));
                var press = open.AddTransition(closed);
                Connect(press, AnimatorConditionMode.If, parameter, duration: 0.045f);
                press.AddCondition(AnimatorConditionMode.If, 0, Enabled);
                Connect(closed.AddTransition(open), AnimatorConditionMode.IfNot, parameter, duration: 0.06f);
                Connect(closed.AddTransition(open), AnimatorConditionMode.IfNot, Enabled);
            }
        }

        private void BuildAudio(AnimatorController fx, Transform rig, AnimationClip empty)
        {
            var samples = PianoAudio.LoadSamples();

            for (int voice = 1; voice <= 4; voice++)
            {
                string parameter = Prefix + "Voice" + voice;
                var node = PianoGeometry.Child(rig, "Voice" + voice, new Vector3(0, 0, 0.04f));
                var source = node.gameObject.AddComponent<AudioSource>();
                var spatial = node.gameObject.AddComponent<VRCSpatialAudioSource>();
                PianoAudio.ConfigureSource(source, spatial, samples[0], far);

                var machine = AddLayer(fx, "Voice " + voice);
                var idle = State(machine, "Silent", empty);
                var stop = idle.AddStateMachineBehaviour<VRCAnimatorPlayAudio>();
                PianoAudio.ConfigureBehaviour(stop, Path(node), samples, 0);

                Connect(machine.AddAnyStateTransition(idle), AnimatorConditionMode.IfNot, Enabled);
                Connect(machine.AddAnyStateTransition(idle), AnimatorConditionMode.Equals, parameter);
                for (int value = 1; value <= 42; value++)
                {
                    var strike = State(machine, "Strike " + value, empty);
                    var transition = machine.AddAnyStateTransition(strike);
                    Connect(transition, AnimatorConditionMode.Equals, parameter, value);
                    transition.AddCondition(AnimatorConditionMode.If, 0, Enabled);
                    var audio = strike.AddStateMachineBehaviour<VRCAnimatorPlayAudio>();
                    PianoAudio.ConfigureBehaviour(audio, Path(node), samples, value);
                }
            }
        }

        private float BuildHands(AnimatorController action, string folder, Animator animator, Transform piano, AnimationClip empty,
            List<(AnimationClip target, AnimationClip replacement)> updates = null)
        {
            var bones = animator.GetComponentsInChildren<Transform>(true);
            var rest = bones.Select(bone => bone.localRotation).ToArray();
            float maximumError = 0;
            for (int side = 0; side < 2; side++)
            {
                bool left = side == 0;
                string hand = left ? "Left" : "Right";
                string parameter = Prefix + "Hand" + (side + 1);
                AnimatorStateMachine machine;
                if (updates == null)
                {
                    machine = AddLayer(action, hand + " hand", PianoPose.HandMask(left, folder + "/" + hand + "Mask.mask"));
                    var off = State(machine, "Neutral", empty);
                    Connect(machine.AddAnyStateTransition(off), AnimatorConditionMode.IfNot, Enabled);
                }
                else
                {
                    machine = action.layers.FirstOrDefault(layer => layer.name == "ZakoPiano " + hand + " hand")?.stateMachine;
                    if (!machine)
                        throw new InvalidOperationException("Missing generated ZakoPiano " + hand + " hand layer.");
                }
                int start = left ? 0 : 10;
                int end = left ? 10 : 21;
                for (int value = start; value <= end; value++)
                {
                    for (int i = 0; i < bones.Length; i++)
                        bones[i].localRotation = rest[i];
                    bool hover = value == end;
                    int note = hover ? (start + end) / 2 : value;
                    string stateName = hover ? "Hover" : "Key " + (note + 1);
                    var target = updates == null ? null : machine.states
                        .FirstOrDefault(child => child.state && child.state.name == stateName).state?.motion as AnimationClip;
                    if (updates != null && (!target ||
                        !AssetDatabase.GetAssetPath(target).StartsWith(OutputRoot + "/", StringComparison.Ordinal)))
                        throw new InvalidOperationException("Missing generated ZakoPiano hand clip " + hand + " / " + stateName + ".");
                    string path = updates == null
                        ? folder + "/" + hand + (hover ? "Hover" : "Key" + note) + ".anim"
                        : null;
                    var motion = PianoPose.Bake(animator, piano, left, note, !hover, left ? leftOffset : rightOffset,
                        path, out float error);
                    maximumError = Mathf.Max(error, maximumError);
                    if (updates != null)
                    {
                        updates.Add((target, motion));
                        continue;
                    }
                    var pose = State(machine, stateName, motion);
                    var transition = machine.AddAnyStateTransition(pose);
                    Connect(transition, AnimatorConditionMode.Equals, parameter, hover ? 0 : note + 1, 0.055f);
                    transition.AddCondition(AnimatorConditionMode.If, 0, Enabled);
                }
            }
            return maximumError;
        }
    }
}
