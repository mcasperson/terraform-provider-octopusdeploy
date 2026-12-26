package schemas

import (
	"regexp"
	"strconv"
)

// ecrRegion is what can be part of the host name of an AWS endpoint. Octopus stores any text, and the AWS client it uses
// then refuses the region each time the feed is used.
var ecrRegion = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

var ecrRoleArn = regexp.MustCompile(`^arn:[a-z-]+:iam::\d{12}:role/\S+$`)

var ecrRoleArnWarning = feedStringWarning{
	description: "should have the form arn:aws:iam::<account>:role/<name>",
	summary:     "The role is not an ARN of an IAM role",
	detail:      "Octopus stores the value without checking it, and AWS refuses it when the feed is used.",
	isValid:     ecrRoleArn.MatchString,
}

var ecrSessionDurationWarning = feedStringWarning{
	description: "should be a whole number of seconds from 900 to 43200",
	summary:     "AWS does not accept the session duration",
	detail:      "Octopus stores the value without checking it, and downloading an image on a deployment target or worker then fails.",
	isValid: func(value string) bool {
		seconds, err := strconv.Atoi(value)
		return err == nil && seconds >= 900 && seconds <= 43200
	},
}
