package queryresp

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

const snsXMLNS = "http://sns.amazonaws.com/doc/2010-03-31/"

// WriteSNSEmpty writes an SNS Query success with empty Result element.
func WriteSNSEmpty(w http.ResponseWriter, action string) {
	writeSNS(w, action, fmt.Sprintf("  <%sResult/>\n", action))
}

// WriteSNSCreateTopic writes CreateTopic result.
func WriteSNSCreateTopic(w http.ResponseWriter, topicARN string) {
	inner := fmt.Sprintf("  <CreateTopicResult>\n    <TopicArn>%s</TopicArn>\n  </CreateTopicResult>\n", escapeXML(topicARN))
	writeSNS(w, "CreateTopic", inner)
}

// WriteSNSPublish writes Publish result.
func WriteSNSPublish(w http.ResponseWriter, messageID string) {
	inner := fmt.Sprintf("  <PublishResult>\n    <MessageId>%s</MessageId>\n  </PublishResult>\n", escapeXML(messageID))
	writeSNS(w, "Publish", inner)
}

// WriteSNSListTopics writes ListTopics result.
func WriteSNSListTopics(w http.ResponseWriter, topicARNs []string) {
	var b strings.Builder
	b.WriteString("  <ListTopicsResult>\n    <Topics>\n")
	for _, arn := range topicARNs {
		b.WriteString(fmt.Sprintf("      <member>\n        <TopicArn>%s</TopicArn>\n      </member>\n", escapeXML(arn)))
	}
	b.WriteString("    </Topics>\n  </ListTopicsResult>\n")
	writeSNS(w, "ListTopics", b.String())
}

// WriteSNSSubscribe writes Subscribe result.
func WriteSNSSubscribe(w http.ResponseWriter, subscriptionARN string) {
	inner := fmt.Sprintf("  <SubscribeResult>\n    <SubscriptionArn>%s</SubscriptionArn>\n  </SubscribeResult>\n", escapeXML(subscriptionARN))
	writeSNS(w, "Subscribe", inner)
}

// WriteSNSListSubscriptionsByTopic writes ListSubscriptionsByTopic result.
func WriteSNSListSubscriptionsByTopic(w http.ResponseWriter, subs []state.StoredSNSSubscription) {
	var b strings.Builder
	b.WriteString("  <ListSubscriptionsByTopicResult>\n    <Subscriptions>\n")
	for _, sub := range subs {
		b.WriteString("      <member>\n")
		b.WriteString(fmt.Sprintf("        <SubscriptionArn>%s</SubscriptionArn>\n", escapeXML(sub.SubscriptionARN)))
		b.WriteString(fmt.Sprintf("        <Owner>%s</Owner>\n", escapeXML(sub.Owner)))
		b.WriteString(fmt.Sprintf("        <Protocol>%s</Protocol>\n", escapeXML(sub.Protocol)))
		b.WriteString(fmt.Sprintf("        <Endpoint>%s</Endpoint>\n", escapeXML(sub.Endpoint)))
		b.WriteString(fmt.Sprintf("        <TopicArn>%s</TopicArn>\n", escapeXML(sub.TopicARN)))
		b.WriteString("      </member>\n")
	}
	b.WriteString("    </Subscriptions>\n  </ListSubscriptionsByTopicResult>\n")
	writeSNS(w, "ListSubscriptionsByTopic", b.String())
}

// WriteSNSGetSubscriptionAttributes writes GetSubscriptionAttributes result.
func WriteSNSGetSubscriptionAttributes(w http.ResponseWriter, attrs map[string]string) {
	writeSNSAttributeResult(w, "GetSubscriptionAttributes", attrs)
}

// WriteSNSGetTopicAttributes writes GetTopicAttributes result.
func WriteSNSGetTopicAttributes(w http.ResponseWriter, attrs map[string]string) {
	writeSNSAttributeResult(w, "GetTopicAttributes", attrs)
}

func writeSNSAttributeResult(w http.ResponseWriter, action string, attrs map[string]string) {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("  <%sResult>\n    <Attributes>\n", action))
	for k, v := range attrs {
		b.WriteString(fmt.Sprintf("      <entry>\n        <key>%s</key>\n        <value>%s</value>\n      </entry>\n", escapeXML(k), escapeXML(v)))
	}
	b.WriteString(fmt.Sprintf("    </Attributes>\n  </%sResult>\n", action))
	writeSNS(w, action, b.String())
}

// WriteSNSError writes an SNS Query error response.
func WriteSNSError(w http.ResponseWriter, fault Fault) {
	if fault.Status == 0 {
		fault.Status = http.StatusBadRequest
	}
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<ErrorResponse xmlns="%s">`+"\n"+
		`  <Error>`+"\n"+
		`    <Type>%s</Type>`+"\n"+
		`    <Code>%s</Code>`+"\n"+
		`    <Message>%s</Message>`+"\n"+
		`  </Error>`+"\n"+
		`  <RequestId>%s</RequestId>`+"\n"+
		`</ErrorResponse>`+"\n",
		snsXMLNS, escapeXML(fault.Type), escapeXML(fault.Code), escapeXML(fault.Message), newRequestID())
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(fault.Status)
	_, _ = w.Write([]byte(body))
}

func writeSNS(w http.ResponseWriter, action, inner string) {
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<%[1]sResponse xmlns="%[2]s">`+"\n"+
		`%[3]s`+
		`  <ResponseMetadata>`+"\n"+
		`    <RequestId>%[4]s</RequestId>`+"\n"+
		`  </ResponseMetadata>`+"\n"+
		`</%[1]sResponse>`+"\n",
		action, snsXMLNS, inner, newRequestID())
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}
