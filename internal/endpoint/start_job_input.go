package endpoint

type startJobInput struct {
	Command string `json:"command" jsonschema:"Bash source passed unchanged to /bin/bash -c, including pipes and quotes."`
}
