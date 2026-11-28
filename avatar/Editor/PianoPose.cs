using System;
using UnityEditor;
using UnityEditor.Animations;
using UnityEngine;

namespace ZakoPiano
{
    internal static class PianoPose
    {
        private static readonly string[] FingerNames = { "Thumb", "Index", "Middle", "Ring", "Little" };

        internal static AnimationClip Bake(Animator model, Transform piano, bool left, int note,
            bool pressed, Vector3 offset, string assetPath, out float error)
        {
            var upper = model.GetBoneTransform(left ? HumanBodyBones.LeftUpperArm : HumanBodyBones.RightUpperArm);
            var lower = model.GetBoneTransform(left ? HumanBodyBones.LeftLowerArm : HumanBodyBones.RightLowerArm);
            var hand = model.GetBoneTransform(left ? HumanBodyBones.LeftHand : HumanBodyBones.RightHand);
            var distal = model.GetBoneTransform(left ? HumanBodyBones.LeftIndexDistal : HumanBodyBones.RightIndexDistal);
            if (!upper || !lower || !hand)
                throw new InvalidOperationException("The Humanoid mapping must include both upper arms, forearms and hands.");

            Vector3 touch = PianoGeometry.Contact(note, pressed ? -0.006f : 0.028f) + offset;
            Vector3 contact = piano.TransformPoint(touch);
            Vector3 wrist = contact;
            Quaternion handRotation = hand.rotation;
            if (distal)
            {
                Vector3 fingerTip = distal.position + (distal.position - distal.parent.position) * 0.65f;
                Vector3 fingerDirection = fingerTip - hand.position;
                if (fingerDirection.sqrMagnitude > 0.000001f)
                {
                    var aim = Quaternion.FromToRotation(fingerDirection, piano.forward);
                    handRotation = aim * hand.rotation;
                    wrist -= aim * fingerDirection;
                }
            }

            AimArm(upper, lower, hand, wrist, piano, left);
            hand.rotation = handRotation;

            Vector3 actualContact = distal
                ? distal.position + (distal.position - distal.parent.position) * 0.65f
                : hand.position;
            error = Vector3.Distance(contact, actualContact) / Mathf.Max(0.0001f, piano.lossyScale.x);

            var pose = new HumanPose();
            using (var handler = new HumanPoseHandler(model.avatar, model.transform))
                handler.GetHumanPose(ref pose);

            string side = left ? "Left" : "Right";
            var clip = new AnimationClip { frameRate = 60 };
            for (int i = 0; i < HumanTrait.MuscleCount; i++)
            {
                string muscle = HumanTrait.MuscleName[i];
                if (!muscle.StartsWith(side + " ", StringComparison.Ordinal))
                    continue;
                string remainder = muscle.Substring(side.Length + 1);
                string property = null;
                if (remainder.StartsWith("Arm ", StringComparison.Ordinal) ||
                    remainder.StartsWith("Forearm ", StringComparison.Ordinal) ||
                    remainder.StartsWith("Hand ", StringComparison.Ordinal))
                    property = muscle;
                foreach (string finger in FingerNames)
                    if (remainder.StartsWith(finger + " ", StringComparison.Ordinal))
                        property = side + "Hand." + finger + "." + remainder.Substring(finger.Length + 1);

                if (property != null)
                    AnimationUtility.SetEditorCurve(clip, EditorCurveBinding.FloatCurve("", typeof(Animator), property),
                        AnimationCurve.Constant(0, 1f / 60, pose.muscles[i]));
            }

            if (assetPath != null)
                AssetDatabase.CreateAsset(clip, assetPath);
            return clip;
        }

        internal static AvatarMask HandMask(bool left, string assetPath)
        {
            var mask = new AvatarMask();
            for (int i = 0; i < (int)AvatarMaskBodyPart.LastBodyPart; i++)
                mask.SetHumanoidBodyPartActive((AvatarMaskBodyPart)i, false);
            mask.SetHumanoidBodyPartActive(left ? AvatarMaskBodyPart.LeftArm : AvatarMaskBodyPart.RightArm, true);
            mask.SetHumanoidBodyPartActive(left ? AvatarMaskBodyPart.LeftFingers : AvatarMaskBodyPart.RightFingers, true);
            AssetDatabase.CreateAsset(mask, assetPath);
            return mask;
        }

        private static void AimArm(Transform upper, Transform lower, Transform hand,
            Vector3 target, Transform piano, bool left)
        {
            Vector3 origin = upper.position;
            float upperLength = Vector3.Distance(origin, lower.position);
            float lowerLength = Vector3.Distance(lower.position, hand.position);
            if (upperLength < 0.001f || lowerLength < 0.001f)
                throw new InvalidOperationException("The mapped arm bones must have distinct positions.");

            Vector3 reach = target - origin;
            Vector3 axis = reach.sqrMagnitude > 0.000001f ? reach.normalized : piano.forward;
            float distance = Mathf.Clamp(reach.magnitude, Mathf.Abs(upperLength - lowerLength) + 0.0001f,
                upperLength + lowerLength - 0.0001f);
            Vector3 pole = Vector3.ProjectOnPlane(-piano.up + piano.right * (left ? -0.55f : 0.55f), axis);
            if (pole.sqrMagnitude < 0.0001f)
                pole = Vector3.ProjectOnPlane(piano.right, axis);
            pole.Normalize();
            float along = (upperLength * upperLength - lowerLength * lowerLength + distance * distance) / (2 * distance);
            float height = Mathf.Sqrt(Mathf.Max(0, upperLength * upperLength - along * along));
            Vector3 elbow = origin + axis * along + pole * height;
            upper.rotation = Quaternion.FromToRotation(lower.position - origin, elbow - origin) * upper.rotation;
            Vector3 solvedWrist = origin + axis * distance;
            lower.rotation = Quaternion.FromToRotation(hand.position - lower.position, solvedWrist - lower.position) * lower.rotation;
        }
    }
}
