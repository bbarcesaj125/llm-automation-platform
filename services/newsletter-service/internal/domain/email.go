package domain

type EmailMessage struct {
	To      []string
	Subject string
	HTML    string
}
