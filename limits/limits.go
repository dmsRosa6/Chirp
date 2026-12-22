package limits

const (
	MaxCommandLen = 16
	MaxTopicLen   = 255
	MaxSubIDLen   = 64
	MaxUserLen    = 64
	MaxPassLen    = 256
	MaxPayload    = 1 << 20

	MaxArgs        = 64
	MaxCommandArgs = 16
	MaxReadBulkLen = MaxPayload + 4096
)
