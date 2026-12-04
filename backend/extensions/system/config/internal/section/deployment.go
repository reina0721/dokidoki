package section

// Historic input spellings are resolved only for explicitly selected slots.
// Slot names are internal selectors, never names read from the environment.
var deploymentInputs = map[string]string{
	"PREVIOUS_MAIL_FROM_SUFFIX":                 "*_EMAIL_SENDER_ADDRESS",
	"PREVIOUS_SECRET_ACCESS_ID":                 "AWS_SECRET_ACCESS_KEY",
	"PREVIOUS_SECRET_ACCESS_KEY":                "AWS_SECRET_ACCESS_SECRET",
	"PREVIOUS_RESOURCE_BINDINGS_FALLBACK":       "AWS_SECRET_NAME",
	"PREVIOUS_SECRET_LOCATION":                  "AWS_SECRET_REGION",
	"PREVIOUS_RESOURCE_BINDINGS":                "AWS_STAGING_BACKEND_SECRET_ID",
	"PREVIOUS_IMAGE_UPLOAD_ENDPOINT":            "CF_IMAGES_ENDPOINT_URL",
	"PREVIOUS_IMAGE_UPLOAD_BEARER_TOKEN":        "CF_IMAGES_TOKEN",
	"PREVIOUS_VIDEO_UPLOAD_BEARER_TOKEN":        "CF_STREAM_TOKEN",
	"PREVIOUS_VIDEO_UPLOAD_ENDPOINT":            "CF_STREAM_TUS_ENDPOINT_URL",
	"PREVIOUS_SECRET_READ_DEPENDENCY_POLICY":    "DEPENDENCY_AWSSECRETS_POLICY",
	"PREVIOUS_IMAGE_SIGNING_DEPENDENCY_POLICY":  "DEPENDENCY_CFIMAGES_POLICY",
	"PREVIOUS_VIDEO_UPLOAD_DEPENDENCY_POLICY":   "DEPENDENCY_CFSTREAM_POLICY",
	"PREVIOUS_VIDEO_INDEX_DEPENDENCY_POLICY":    "DEPENDENCY_ELASTICVIDEO_POLICY",
	"PREVIOUS_EMAIL_DELIVERY_DEPENDENCY_POLICY": "DEPENDENCY_SMTP_POLICY",
	"PREVIOUS_MAIL_FROM_ADDRESS":                "DOKIDOKI_EMAIL_SENDER_ADDRESS",
	"PREVIOUS_VIDEO_SEARCH_SHARED_PASSWORD":     "ELASTICSEARCH_ADMIN_PASSWORD",
	"PREVIOUS_VIDEO_SEARCH_SHARED_USER":         "ELASTICSEARCH_ADMIN_USERNAME",
	"PREVIOUS_VIDEO_SEARCH_ENDPOINTS":           "ELASTICSEARCH_CLUSTER_HOST",
	"PREVIOUS_VIDEO_SEARCH_READ_PASSWORD":       "ELASTICSEARCH_READ_PASSWORD",
	"PREVIOUS_VIDEO_SEARCH_READ_USER":           "ELASTICSEARCH_READ_USERNAME",
	"PREVIOUS_VIDEO_SEARCH_TARGET":              "ELASTICSEARCH_VIDEO_INDEX",
	"PREVIOUS_VIDEO_SEARCH_WRITE_PASSWORD":      "ELASTICSEARCH_WRITE_PASSWORD",
	"PREVIOUS_VIDEO_SEARCH_WRITE_USER":          "ELASTICSEARCH_WRITE_USERNAME",
	"PREVIOUS_CONNECTION_HOST":                  "MONGODB_CLUSTER_HOST",
	"PREVIOUS_DATABASE_MAX_POOL_SIZE":           "MONGODB_MAX_POOL_SIZE",
	"PREVIOUS_DATABASE_NAME":                    "MONGODB_NAME",
	"PREVIOUS_DATABASE_PASSWORD":                "MONGODB_PASSWORD",
	"PREVIOUS_CONNECTION_PROTOCOL":              "MONGODB_PROTOCOL",
	"PREVIOUS_DATABASE_TIMEOUT":                 "MONGODB_TIMEOUT",
	"PREVIOUS_DATABASE_TLS_CA_BASE64":           "MONGODB_TLS_CA_BASE64",
	"PREVIOUS_DATABASE_TLS_CERT_BASE64":         "MONGODB_TLS_CERT_BASE64",
	"PREVIOUS_DATABASE_TLS_KEY_BASE64":          "MONGODB_TLS_KEY_BASE64",
	"PREVIOUS_DATABASE_URI":                     "MONGODB_URI",
	"PREVIOUS_DATABASE_USERNAME":                "MONGODB_USERNAME",
	"PREVIOUS_MAINTENANCE_MODE":                 "MONGO_MAINTENANCE_MODE",
	"PREVIOUS_MAINTENANCE_REPAIR":               "MONGO_MAINTENANCE_REPAIR",
	"PREVIOUS_MAINTENANCE_REPORT":               "MONGO_MAINTENANCE_REPORT",
	"PREVIOUS_MAIL_DELIVERY_HOST":               "SMTP_ENDPOINT",
	"PREVIOUS_MAIL_DELIVERY_PASSWORD":           "SMTP_PASSWORD",
	"PREVIOUS_MAIL_DELIVERY_PORT":               "SMTP_PORT",
	"PREVIOUS_MAIL_DELIVERY_USER":               "SMTP_USER_NAME",
	"PREVIOUS_TELEMETRY_TRACE_ENDPOINT":         "TELEMETRY_ZIPKIN_URL",
}

func PreviousField(slot string) (string, bool) { field, ok := deploymentInputs[slot]; return field, ok }

// The old name is rendered only when an old input supplies the rejected value.
func PreviousOwner(current string) string {
	switch current {
	case "system.database.pool":
		return "system.mongo.pool"
	case "system.maintenance.run":
		return "system.mongomaintenance.run"
	case "integrations.imageupload.sign":
		return "integrations.cfimages.sign"
	case "integrations.videoupload.create":
		return "integrations.cfstream.create"
	case "integrations.videosearch.index":
		return "integrations.elasticvideo.index"
	case "integrations.secretreader.read":
		return "integrations.awssecrets.read"
	case "integrations.maildelivery.delivery":
		return "integrations.smtp.delivery"
	default:
		return ""
	}
}
