package kube

func SanitizePod(o Object) bool {
	if o.Metadata.DeletionTimestamp != nil {
		return false
	}
	phase := o.Status.Phase
	if phase == "Succeeded" || phase == "Failed" {
		return true
	}
	if SanitizeStatus(o.Str("status", "reason")) {
		return true
	}
	_, _, _, status := PodState(o)
	return SanitizeStatus(status)
}

func SanitizeStatus(status string) bool {
	switch status {
	case "Succeeded", "Failed", "Evicted", "Completed", "ContainerStatusUnknown",
		"Error", "NodeLost", "UnexpectedAdmissionError", "DeadlineExceeded":
		return true
	}
	return false
}
