package controllers

import (
	"errors"
	"os"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/yaml"
)

// addTolerations appends the YAML tolerations from the TOLERATIONS environment
// variable to the pod spec. It returns an error if the variable is unset or invalid.
func addTolerations(spec *corev1.PodSpec) error {
	raw := os.Getenv("TOLERATIONS")
	if raw == "" {
		return errors.New("TOLERATIONS environment variable is not set")
	}
	var tolerations []corev1.Toleration
	if err := yaml.Unmarshal([]byte(raw), &tolerations); err != nil {
		return err
	}
	spec.Tolerations = append(spec.Tolerations, tolerations...)
	return nil
}
