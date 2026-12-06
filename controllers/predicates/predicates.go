// Package predicates provide Kubernetes controller implementations for managing
// PersistentVolumeClaims, Deployments, StatefulSets, and VolumeSnapshots.
// This file contains predicate functions that filter Kubernetes events to determine
// which resources should trigger reconciliation loops.
package predicates

import (
	"os"
	"reflect"
	"slices"
	"strings"

	. "github.com/vishnu-chegondi/gke-gen4-np-migrator/controllers/constants"
	appv1 "k8s.io/api/apps/v1"
	v1 "k8s.io/api/core/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
)

// hasRequiredConfigs checks if a PersistentVolumeClaim has the required storage class
// configuration for migration. It validates that the OLD_STORAGE_CLASSES environment
// variable is set and that the PVC's storage class matches one of the configured old
// storage classes that should be migrated.
//
// Parameters:
//   - obj: The Kubernetes object to check (expected to be a PersistentVolumeClaim)
//
// Returns:
//   - true if the object is a PVC with a storage class that matches one of the
//     old storage classes configured for migration
//   - false if the environment variable is not set, the object is not a PVC,
//     the PVC has no storage class, or the storage class doesn't match
func hasRequiredConfigs(obj client.Object) bool {
	logger := ctrl.Log.WithName("predicates").WithName("CodeAmenity")
	oldStorageClasses := os.Getenv("OLD_STORAGE_CLASSES")
	if oldStorageClasses == "" {
		logger.Error(nil, "OLD_STORAGE_CLASSES environment variable is not set")
		return false
	}

	pvc, okPVC := obj.(*v1.PersistentVolumeClaim)
	if !okPVC {
		return false
	}

	if pvc.Spec.StorageClassName == nil {
		return false
	}

	storageClassSeq := strings.Split(oldStorageClasses, ",")
	return slices.Contains(storageClassSeq, *pvc.Spec.StorageClassName)
}

// newPredicate builds a predicate that reacts only to Create and Update events;
// Delete and Generic events never trigger reconciliation.
func newPredicate(create func(client.Object) bool, update func(old, new client.Object) bool) predicate.Predicate {
	return predicate.Funcs{
		CreateFunc:  func(e event.CreateEvent) bool { return create(e.Object) },
		UpdateFunc:  func(e event.UpdateEvent) bool { return update(e.ObjectOld, e.ObjectNew) },
		DeleteFunc:  func(event.DeleteEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
	}
}

func hasAnnotation(obj client.Object) bool {
	_, ok := obj.GetAnnotations()[AnnotationKEY]
	return ok
}

func annotationChanged(old, new client.Object) bool {
	return old.GetAnnotations()[AnnotationKEY] != new.GetAnnotations()[AnnotationKEY]
}

// DeploymentPredicate triggers reconciliation when a Deployment is created with the
// migration annotation, or when its migration annotation or volumes change.
func DeploymentPredicate() predicate.Predicate {
	return newPredicate(hasAnnotation, func(old, new client.Object) bool {
		if annotationChanged(old, new) {
			return true
		}
		o, okOld := old.(*appv1.Deployment)
		n, okNew := new.(*appv1.Deployment)
		return okOld && okNew && !reflect.DeepEqual(o.Spec.Template.Spec.Volumes, n.Spec.Template.Spec.Volumes)
	})
}

// PVCPredicate triggers reconciliation when a PVC is created with the migration
// annotation, or the annotation changes, and the PVC matches the configured old storage classes.
func PVCPredicate() predicate.Predicate {
	return newPredicate(
		func(obj client.Object) bool { return hasAnnotation(obj) && hasRequiredConfigs(obj) },
		func(old, new client.Object) bool { return annotationChanged(old, new) && hasRequiredConfigs(new) },
	)
}

// SnapshotPredicate triggers reconciliation when a VolumeSnapshot is created with the
// migration annotation or when that annotation changes.
func SnapshotPredicate() predicate.Predicate {
	return newPredicate(hasAnnotation, annotationChanged)
}

// StsPredicate triggers reconciliation when a StatefulSet is created with the migration
// annotation, or when its annotation, replica count (increase) or volume claim templates change.
func StsPredicate() predicate.Predicate {
	return newPredicate(hasAnnotation, func(old, new client.Object) bool {
		if annotationChanged(old, new) {
			return true
		}
		o, okOld := old.(*appv1.StatefulSet)
		n, okNew := new.(*appv1.StatefulSet)
		if !okOld || !okNew {
			return false
		}
		return *o.Spec.Replicas < *n.Spec.Replicas ||
			!reflect.DeepEqual(o.Spec.VolumeClaimTemplates, n.Spec.VolumeClaimTemplates)
	})
}
