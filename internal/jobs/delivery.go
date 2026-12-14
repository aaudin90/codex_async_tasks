package jobs

type Delivery string

const (
	Pending     Delivery = "pending"
	Accepted    Delivery = "accepted"
	Unconfirmed Delivery = "unconfirmed"
)
