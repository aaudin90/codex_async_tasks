package appserver

type queueReceipt struct {
	ID        string `json:"id"`
	MessageID string `json:"clientUserMessageId"`
}
