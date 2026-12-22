import {
  ChangeMessageVisibilityCommand,
  CreateQueueCommand,
  DeleteMessageCommand,
  DeleteQueueCommand,
  GetQueueAttributesCommand,
  ListQueuesCommand,
  PurgeQueueCommand,
  ReceiveMessageCommand,
  SendMessageCommand,
  SetQueueAttributesCommand,
  StartMessageMoveTaskCommand,
  SQSClient,
  type QueueAttributeName,
} from '@aws-sdk/client-sqs';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new SQSClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

/** Simulith local AWS account id (matches runtime default). */
export const simulithAccountId = '000000000000';

export function sqsQueueArn(queueName: string): string {
  return `arn:aws:sqs:${awsRegion}:${simulithAccountId}:${queueName}`;
}

export type QueueInfo = {
  name: string;
  url: string;
};

export type RedrivePolicy = {
  deadLetterTargetArn: string;
  maxReceiveCount: number;
};

export type QueueAttributes = {
  queueArn: string;
  visibilityTimeout: number;
  delaySeconds: number;
  messageRetentionPeriod: number;
  maximumMessageSize: number;
  approximateMessages: number;
  approximateNotVisible: number;
  approximateDelayed: number;
  redrivePolicy?: RedrivePolicy;
  fifo: boolean;
};

const ALL_ATTR_NAMES: QueueAttributeName[] = [
  'QueueArn',
  'FifoQueue',
  'ContentBasedDeduplication',
  'VisibilityTimeout',
  'DelaySeconds',
  'MessageRetentionPeriod',
  'MaximumMessageSize',
  'ApproximateNumberOfMessages',
  'ApproximateNumberOfMessagesNotVisible',
  'ApproximateNumberOfMessagesDelayed',
  'RedrivePolicy',
] as QueueAttributeName[];

function parseIntAttr(attrs: Record<string, string>, key: string, fallback: number): number {
  const raw = attrs[key];
  if (raw === undefined || raw === '') return fallback;
  const n = Number.parseInt(raw, 10);
  return Number.isFinite(n) ? n : fallback;
}

function parseRedrivePolicy(raw?: string): RedrivePolicy | undefined {
  if (!raw?.trim()) return undefined;
  try {
    const parsed = JSON.parse(raw) as {
      deadLetterTargetArn?: string;
      maxReceiveCount?: number;
    };
    if (!parsed.deadLetterTargetArn) return undefined;
    return {
      deadLetterTargetArn: parsed.deadLetterTargetArn,
      maxReceiveCount: parsed.maxReceiveCount ?? 3,
    };
  } catch {
    return undefined;
  }
}

export function dlqNameFromArn(arn: string): string {
  const parts = arn.split(':');
  return parts[parts.length - 1] ?? arn;
}

export function parseQueueAttributes(attrs: Record<string, string>): QueueAttributes {
  const redrive = parseRedrivePolicy(attrs.RedrivePolicy);
  const nameFromArn = attrs.QueueArn ? dlqNameFromArn(attrs.QueueArn) : '';
  return {
    queueArn: attrs.QueueArn ?? '',
    visibilityTimeout: parseIntAttr(attrs, 'VisibilityTimeout', 30),
    delaySeconds: parseIntAttr(attrs, 'DelaySeconds', 0),
    messageRetentionPeriod: parseIntAttr(attrs, 'MessageRetentionPeriod', 345600),
    maximumMessageSize: parseIntAttr(attrs, 'MaximumMessageSize', 262144),
    approximateMessages: parseIntAttr(attrs, 'ApproximateNumberOfMessages', 0),
    approximateNotVisible: parseIntAttr(attrs, 'ApproximateNumberOfMessagesNotVisible', 0),
    approximateDelayed: parseIntAttr(attrs, 'ApproximateNumberOfMessagesDelayed', 0),
    redrivePolicy: redrive,
    fifo:
      attrs.FifoQueue === 'true' ||
      attrs.FifoQueue === 'True' ||
      nameFromArn.endsWith('.fifo'),
  };
}

export async function listQueues(): Promise<QueueInfo[]> {
  const out = await client.send(new ListQueuesCommand({}));
  return (out.QueueUrls ?? [])
    .map((url) => {
      const name = url.split('/').pop() ?? url;
      return { name, url };
    })
    .sort((a, b) => a.name.localeCompare(b.name));
}

export async function getQueueAttributes(queueUrl: string): Promise<QueueAttributes> {
  const out = await client.send(
    new GetQueueAttributesCommand({
      QueueUrl: queueUrl,
      AttributeNames: ALL_ATTR_NAMES,
    }),
  );
  return parseQueueAttributes(out.Attributes ?? {});
}

export async function createQueue(
  queueName: string,
  attributes: {
    visibilityTimeout?: number;
    messageRetentionPeriod?: number;
    delaySeconds?: number;
    redrivePolicy?: RedrivePolicy;
    fifo?: boolean;
    contentBasedDeduplication?: boolean;
  },
): Promise<string> {
  const attrs: Record<string, string> = {};
  if (attributes.fifo) {
    attrs.FifoQueue = 'true';
  }
  if (attributes.contentBasedDeduplication) {
    attrs.ContentBasedDeduplication = 'true';
  }
  if (attributes.visibilityTimeout !== undefined) {
    attrs.VisibilityTimeout = String(attributes.visibilityTimeout);
  }
  if (attributes.messageRetentionPeriod !== undefined) {
    attrs.MessageRetentionPeriod = String(attributes.messageRetentionPeriod);
  }
  if (attributes.delaySeconds !== undefined) {
    attrs.DelaySeconds = String(attributes.delaySeconds);
  }
  if (attributes.redrivePolicy) {
    attrs.RedrivePolicy = JSON.stringify({
      deadLetterTargetArn: attributes.redrivePolicy.deadLetterTargetArn,
      maxReceiveCount: attributes.redrivePolicy.maxReceiveCount,
    });
  }
  const out = await client.send(
    new CreateQueueCommand({
      QueueName: queueName,
      Attributes: Object.keys(attrs).length ? attrs : undefined,
    }),
  );
  if (!out.QueueUrl) {
    throw new Error('CreateQueue did not return a queue URL');
  }
  return out.QueueUrl;
}

export async function setQueueAttributes(
  queueUrl: string,
  attributes: {
    visibilityTimeout?: number;
    messageRetentionPeriod?: number;
    delaySeconds?: number;
    redrivePolicy?: RedrivePolicy | null;
  },
): Promise<void> {
  const attrs: Record<string, string> = {};
  if (attributes.visibilityTimeout !== undefined) {
    attrs.VisibilityTimeout = String(attributes.visibilityTimeout);
  }
  if (attributes.messageRetentionPeriod !== undefined) {
    attrs.MessageRetentionPeriod = String(attributes.messageRetentionPeriod);
  }
  if (attributes.delaySeconds !== undefined) {
    attrs.DelaySeconds = String(attributes.delaySeconds);
  }
  if (attributes.redrivePolicy === null) {
    attrs.RedrivePolicy = '';
  } else if (attributes.redrivePolicy) {
    attrs.RedrivePolicy = JSON.stringify({
      deadLetterTargetArn: attributes.redrivePolicy.deadLetterTargetArn,
      maxReceiveCount: attributes.redrivePolicy.maxReceiveCount,
    });
  }
  await client.send(
    new SetQueueAttributesCommand({
      QueueUrl: queueUrl,
      Attributes: attrs,
    }),
  );
}

export async function deleteQueue(queueUrl: string): Promise<void> {
  await client.send(new DeleteQueueCommand({ QueueUrl: queueUrl }));
}

export async function sendMessage(
  queueUrl: string,
  body: string,
  fifo?: { messageGroupId: string; messageDeduplicationId?: string },
): Promise<void> {
  await client.send(
    new SendMessageCommand({
      QueueUrl: queueUrl,
      MessageBody: body,
      MessageGroupId: fifo?.messageGroupId,
      MessageDeduplicationId: fifo?.messageDeduplicationId,
    }),
  );
}

export type ReceivedMessage = {
  messageId: string;
  body: string;
  receiptHandle: string;
  receiveCount: number;
};

export async function receiveMessages(
  queueUrl: string,
  maxMessages: number,
): Promise<ReceivedMessage[]> {
  const capped = Math.min(10, Math.max(1, maxMessages));
  const out = await client.send(
    new ReceiveMessageCommand({
      QueueUrl: queueUrl,
      MaxNumberOfMessages: capped,
      WaitTimeSeconds: 0,
      AttributeNames: ['ApproximateReceiveCount' as unknown as QueueAttributeName],
    }),
  );
  return (out.Messages ?? [])
    .filter((m) => m.ReceiptHandle && m.MessageId)
    .map((m) => ({
      messageId: m.MessageId!,
      body: m.Body ?? '',
      receiptHandle: m.ReceiptHandle!,
      receiveCount: Number.parseInt(m.Attributes?.ApproximateReceiveCount ?? '1', 10) || 1,
    }));
}

export async function deleteMessage(queueUrl: string, receiptHandle: string): Promise<void> {
  await client.send(
    new DeleteMessageCommand({ QueueUrl: queueUrl, ReceiptHandle: receiptHandle }),
  );
}

export async function changeMessageVisibility(
  queueUrl: string,
  receiptHandle: string,
  visibilityTimeout: number,
): Promise<void> {
  await client.send(
    new ChangeMessageVisibilityCommand({
      QueueUrl: queueUrl,
      ReceiptHandle: receiptHandle,
      VisibilityTimeout: visibilityTimeout,
    }),
  );
}

export async function purgeQueue(queueUrl: string): Promise<void> {
  await client.send(new PurgeQueueCommand({ QueueUrl: queueUrl }));
}

/** Redrive visible messages from a DLQ back to a source queue (or the sole source when omitted). */
export async function startDlqRedrive(
  dlqArn: string,
  destinationArn?: string,
): Promise<string | undefined> {
  const out = await client.send(
    new StartMessageMoveTaskCommand({
      SourceArn: dlqArn,
      DestinationArn: destinationArn,
    }),
  );
  return out.TaskHandle;
}
