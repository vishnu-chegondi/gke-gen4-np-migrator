package controllers

import (
	"context"
	"errors"
	"os"

	snapshotv1 "github.com/kubernetes-csi/external-snapshotter/client/v8/apis/volumesnapshot/v1"
	"github.com/vishnu-chegondi/gke-gen4-np-migrator/controllers/constants"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/yaml"
)

var errSnapshotNotReady = errors.New("snapshot is not ready")

// CreateSnapshotForPVC creates a VolumeSnapshot from a PersistentVolumeClaim.
// It requires the VOLUME_SNAPHOT_CLASS environment variable to be set.
// The snapshot is created with the name "{pvc-name}-snapshot" in the same namespace as the PVC.
// The original PVC metadata is stored in the snapshot's annotations for later restoration.
// If a snapshot with the same name already exists, the function returns without error.
//
// Parameters:
//   - ctx: The context for the operation
//   - pvc: The PersistentVolumeClaim to create a snapshot from
//
// Returns an error if:
//   - VOLUME_SNAPHOT_CLASS environment variable is not set
//   - PVC metadata cannot be marshaled to YAML
//   - Snapshot creation fails
func (r *PVCController) CreateSnapshotForPVC(ctx context.Context, pvc *v1.PersistentVolumeClaim) error {
	logger := log.FromContext(ctx)
	snapshotClass := os.Getenv("VOLUME_SNAPHOT_CLASS")
	if snapshotClass == "" {
		logger.Error(nil, "VOLUME_SNAPHOT_CLASS environment variable is not set")
		return errors.New("VOLUME_SNAPHOT_CLASS environment variable is not set")
	}

	key := types.NamespacedName{Namespace: pvc.Namespace, Name: pvc.Name + "-snapshot"}
	if err := r.APIReader.Get(ctx, key, &snapshotv1.VolumeSnapshot{}); err != nil {
		if err = r.createSnapshot(ctx, pvc, key, snapshotClass); err != nil {
			logger.Error(err, "Error creating snapshot")
			return err
		}
	}
	logger.Info("Snapshot created", "snapshot", key)
	return nil
}

func (r *PVCController) createSnapshot(ctx context.Context, pvc *v1.PersistentVolumeClaim,
	key types.NamespacedName, snapshotClass string,
) error {
	pvcYaml, err := yaml.Marshal(pvc)
	if err != nil {
		return err
	}
	return r.Create(ctx, &snapshotv1.VolumeSnapshot{
		ObjectMeta: metav1.ObjectMeta{
			Name:      key.Name,
			Namespace: key.Namespace,
			Annotations: map[string]string{
				constants.AnnotationKEY:    constants.Enabled,
				constants.PVCAnnotationKey: string(pvcYaml),
			},
		},
		Spec: snapshotv1.VolumeSnapshotSpec{
			Source:                  snapshotv1.VolumeSnapshotSource{PersistentVolumeClaimName: &pvc.Name},
			VolumeSnapshotClassName: &snapshotClass,
		},
	})
}

// WaitForSnapshotCompletion checks the VolumeSnapshot associated with a PVC once.
// It returns errSnapshotNotReady while the snapshot is pending so the reconciler can
// requeue without occupying a worker. Once ready, it updates the PVC annotation.
//
// Parameters:
//   - ctx: The context for the operation
//   - pvc: The PersistentVolumeClaim whose snapshot completion is being waited for
//
// Returns an error if:
//   - Unable to get the fresh PVC object
//   - Unable to update the PVC annotation after snapshot completion
func (r *PVCController) WaitForSnapshotCompletion(ctx context.Context, pvc *v1.PersistentVolumeClaim) error {
	if value, exists := pvc.Annotations[constants.AnnotationKEY]; exists && value != "snapshot-in-progress" {
		return nil
	}
	logger := log.FromContext(ctx)

	snapshotObjectKey := types.NamespacedName{
		Namespace: pvc.Namespace,
		Name:      pvc.Name + "-snapshot",
	}
	logger.Info("Waiting for snapshot to complete", "snapshot", snapshotObjectKey)
	var snapshot snapshotv1.VolumeSnapshot
	if err := r.APIReader.Get(ctx, snapshotObjectKey, &snapshot); err != nil {
		return err
	}
	if !SnapshotAvailable(&snapshot) {
		logger.Info("Snapshot not yet available", "snapshot", snapshotObjectKey)
		return errSnapshotNotReady
	}
	logger.Info("Snapshot completed", "snapshot", snapshotObjectKey)
	freshPVC := v1.PersistentVolumeClaim{}
	pvcNamespacedName := types.NamespacedName{Name: pvc.Name, Namespace: pvc.Namespace}
	if err := r.APIReader.Get(ctx, pvcNamespacedName, &freshPVC); err != nil {
		return err
	}
	ensureAnnotations(&freshPVC)
	freshPVC.Annotations[constants.AnnotationKEY] = SnapshotCompleted
	return r.Update(ctx, &freshPVC)
}

// SnapshotAvailable checks if a VolumeSnapshot is ready to use.
// A snapshot is considered available when its Status is not nil,
// ReadyToUse is not nil, and ReadyToUse is true.
//
// Parameters:
//   - snapshot: The VolumeSnapshot to check
//
// Returns:
//   - true if the snapshot is ready to use
//   - false otherwise
func SnapshotAvailable(snapshot *snapshotv1.VolumeSnapshot) bool {
	return snapshot.Status != nil && snapshot.Status.ReadyToUse != nil && *snapshot.Status.ReadyToUse
}
