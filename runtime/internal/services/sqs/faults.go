package sqs

// sqsFaultQueueDoesNotExist is the AWS Query error code for a missing queue.
// Real AWS uses this code (not the shape name) in Query XML responses.
const sqsFaultQueueDoesNotExist = "AWS.SimpleQueueService.NonExistentQueue"

// sqsQueryCodeToJSONShape maps Query/XML error codes to Smithy shape names for AWS JSON 1.0.
// Terraform AWS provider (SDK v2) treats QueueDoesNotExist as NotFound during destroy wait.
func sqsQueryCodeToJSONShape(queryCode string) string {
	switch queryCode {
	case sqsFaultQueueDoesNotExist:
		return "QueueDoesNotExist"
	case "AWS.SimpleQueueService.QueueDeletedRecently":
		return "QueueDeletedRecently"
	case "AWS.SimpleQueueService.QueueNameExists":
		return "QueueNameExists"
	case "AWS.SimpleQueueService.PurgeQueueInProgress":
		return "PurgeQueueInProgress"
	default:
		return queryCode
	}
}
