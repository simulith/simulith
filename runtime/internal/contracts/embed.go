package contracts

import _ "embed"

//go:embed models/dynamodb-2012-08-10.json
var dynamoDBModel []byte

//go:embed models/ssm-2014-11-06.json
var ssmModel []byte

//go:embed models/sqs-2012-11-05.json
var sqsModel []byte
