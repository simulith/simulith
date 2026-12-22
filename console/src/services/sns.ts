import {
  CreateTopicCommand,
  DeleteTopicCommand,
  GetTopicAttributesCommand,
  ListSubscriptionsByTopicCommand,
  ListTopicsCommand,
  PublishCommand,
  SetTopicAttributesCommand,
  SubscribeCommand,
  UnsubscribeCommand,
  SNSClient,
} from '@aws-sdk/client-sns';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new SNSClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type SNSTopicSummary = {
  topicArn: string;
  name: string;
};

export type SNSSubscriptionSummary = {
  subscriptionArn: string;
  topicArn: string;
  protocol: string;
  endpoint: string;
};

export async function listTopics(): Promise<SNSTopicSummary[]> {
  const out = await client.send(new ListTopicsCommand({}));
  return (out.Topics ?? [])
    .map((t) => {
      const topicArn = t.TopicArn ?? '';
      const name = topicArn.split(':').pop() ?? topicArn;
      return { topicArn, name };
    })
    .filter((t) => t.topicArn !== '')
    .sort((a, b) => a.name.localeCompare(b.name));
}

export async function listSubscriptionsByTopic(
  topicArn: string,
): Promise<SNSSubscriptionSummary[]> {
  const out = await client.send(new ListSubscriptionsByTopicCommand({ TopicArn: topicArn }));
  return (out.Subscriptions ?? [])
    .map((s) => ({
      subscriptionArn: s.SubscriptionArn ?? '',
      topicArn: s.TopicArn ?? topicArn,
      protocol: s.Protocol ?? '',
      endpoint: s.Endpoint ?? '',
    }))
    .filter((s) => s.subscriptionArn !== '')
    .sort((a, b) => a.subscriptionArn.localeCompare(b.subscriptionArn));
}

export async function createTopic(name: string, options?: { fifo?: boolean }): Promise<string> {
  const trimmed = name.trim();
  const out = await client.send(
    new CreateTopicCommand({
      Name: trimmed,
      Attributes: options?.fifo ? { FifoTopic: 'true' } : undefined,
    }),
  );
  const topicArn = out.TopicArn;
  if (!topicArn) throw new Error('CreateTopic did not return TopicArn');
  return topicArn;
}

export async function subscribeToTopic(
  topicArn: string,
  protocol: string,
  endpoint: string,
  filterPolicy?: string,
): Promise<string> {
  const policy = filterPolicy?.trim();
  const out = await client.send(
    new SubscribeCommand({
      TopicArn: topicArn,
      Protocol: protocol.trim(),
      Endpoint: endpoint.trim(),
      Attributes: policy ? { FilterPolicy: policy } : undefined,
    }),
  );
  return out.SubscriptionArn ?? '';
}

export async function publishToTopic(
  topicArn: string,
  message: string,
  subject?: string,
  extra?: {
    messageGroupId?: string;
    messageDeduplicationId?: string;
    messageAttributes?: Record<string, string>;
  },
): Promise<string> {
  const attributes: Record<string, { DataType: string; StringValue: string }> = {};
  for (const [name, value] of Object.entries(extra?.messageAttributes ?? {})) {
    const key = name.trim();
    if (!key) continue;
    attributes[key] = { DataType: 'String', StringValue: value };
  }
  const out = await client.send(
    new PublishCommand({
      TopicArn: topicArn,
      Message: message,
      Subject: subject?.trim() || undefined,
      MessageGroupId: extra?.messageGroupId?.trim() || undefined,
      MessageDeduplicationId: extra?.messageDeduplicationId?.trim() || undefined,
      MessageAttributes: Object.keys(attributes).length > 0 ? attributes : undefined,
    }),
  );
  return out.MessageId ?? '';
}

export async function deleteTopic(topicArn: string): Promise<void> {
  await client.send(new DeleteTopicCommand({ TopicArn: topicArn }));
}

export async function unsubscribe(subscriptionArn: string): Promise<void> {
  await client.send(new UnsubscribeCommand({ SubscriptionArn: subscriptionArn }));
}

export async function getTopicAttributes(topicArn: string): Promise<Record<string, string>> {
  const out = await client.send(new GetTopicAttributesCommand({ TopicArn: topicArn }));
  return { ...(out.Attributes ?? {}) };
}

export async function setTopicAttribute(
  topicArn: string,
  attributeName: string,
  attributeValue: string,
): Promise<void> {
  await client.send(
    new SetTopicAttributesCommand({
      TopicArn: topicArn,
      AttributeName: attributeName.trim(),
      AttributeValue: attributeValue,
    }),
  );
}
