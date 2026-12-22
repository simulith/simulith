export type AdminStatus = {
  status: string;
  listen?: string;
  region?: string;
  message?: string;
};

export type AdminAction = {
  status: string;
  action?: string;
  message?: string;
};

async function parseJSON<T>(res: Response): Promise<T> {
  const data = (await res.json()) as T;
  if (!res.ok) {
    const err = data as AdminStatus;
    throw new Error(err.message ?? `request failed (${res.status})`);
  }
  return data;
}

export async function fetchStatus(): Promise<AdminStatus> {
  const res = await fetch('/_simulith/v1/status');
  return parseJSON<AdminStatus>(res);
}

export async function postSeed(): Promise<AdminAction> {
  const res = await fetch('/_simulith/v1/seed', { method: 'POST' });
  return parseJSON<AdminAction>(res);
}

export async function postReset(): Promise<AdminAction> {
  const res = await fetch('/_simulith/v1/reset', { method: 'POST' });
  return parseJSON<AdminAction>(res);
}

export async function fetchHealth(): Promise<{ status: string }> {
  const res = await fetch(`${import.meta.env.VITE_RUNTIME_BASE ?? '/runtime'}/health`);
  return parseJSON<{ status: string }>(res);
}

export type PeekMessage = {
  messageId: string;
  body: string;
  md5Body?: string;
  delaySeconds?: number;
  visibleAfter?: string;
  receiveCount?: number;
};

export type QueuePeek = {
  status: string;
  queueName: string;
  messages: PeekMessage[];
};

export async function fetchQueuePeek(queueName: string): Promise<QueuePeek> {
  const res = await fetch(
    `/_simulith/v1/sqs/messages?queueName=${encodeURIComponent(queueName)}`,
  );
  return parseJSON<QueuePeek>(res);
}

export type EventBridgeTargetPeek = {
  id: string;
  arn: string;
  inputJson?: string;
};

export type EventBridgeRulePeek = {
  name: string;
  arn: string;
  scheduleExpression: string;
  state: string;
  description?: string;
  eventBusName: string;
  lastInvokedAt?: string;
  createdAt?: string;
  targets: EventBridgeTargetPeek[];
};

export type EventBridgeRulesPeek = {
  status: string;
  rules: EventBridgeRulePeek[];
};

export async function fetchEventBridgeRules(): Promise<EventBridgeRulesPeek> {
  const res = await fetch('/_simulith/v1/eventbridge/rules');
  return parseJSON<EventBridgeRulesPeek>(res);
}

export type SESOutboxMessage = {
  messageId: string;
  source: string;
  destinations: string[];
  subject?: string;
  htmlBody?: string;
  textBody?: string;
  rawData?: string;
  templateName?: string;
  templateData?: string;
  createdAt?: string;
};

export type SESOutboxPeek = {
  status: string;
  messages: SESOutboxMessage[];
};

export async function fetchSESOutbox(limit = 50): Promise<SESOutboxPeek> {
  const res = await fetch(`/_simulith/v1/ses/outbox?limit=${encodeURIComponent(String(limit))}`);
  return parseJSON<SESOutboxPeek>(res);
}

export async function deleteSESOutboxMessage(messageId: string): Promise<void> {
  const id = messageId.trim();
  if (!id) throw new Error('Message id is required');
  const res = await fetch(
    `/_simulith/v1/ses/outbox?messageId=${encodeURIComponent(id)}`,
    { method: 'DELETE' },
  );
  await parseJSON<{ status: string }>(res);
}

export type SNSPublishPeek = {
  topicArn: string;
  messageId: string;
  subject?: string;
  body: string;
  publishedAt?: string;
};

export type SNSMessagesPeek = {
  status: string;
  messages: SNSPublishPeek[];
};

export async function fetchSNSMessages(limit = 50, topicArn?: string): Promise<SNSMessagesPeek> {
  const params = new URLSearchParams({ limit: String(limit) });
  if (topicArn) {
    params.set('topicArn', topicArn);
  }
  const res = await fetch(`/_simulith/v1/sns/messages?${params.toString()}`);
  return parseJSON<SNSMessagesPeek>(res);
}

export type CloudWatchEventPeek = {
  timestampMs: number;
  message: string;
  ingestionTimeMs?: number;
};

export type CloudWatchEventsPeek = {
  status: string;
  logGroupName: string;
  logStreamName: string;
  events: CloudWatchEventPeek[];
};

export async function fetchCloudWatchEvents(
  logGroupName: string,
  logStreamName: string,
  limit = 50,
): Promise<CloudWatchEventsPeek> {
  const params = new URLSearchParams({
    logGroupName,
    logStreamName,
    limit: String(limit),
  });
  const res = await fetch(`/_simulith/v1/cloudwatch/events?${params.toString()}`);
  return parseJSON<CloudWatchEventsPeek>(res);
}

export type InspectorRequest = {
  id: string;
  timestamp: string;
  method: string;
  path: string;
  service: string;
  action: string;
  statusCode: number;
  durationMs: number;
  clientIp?: string;
  headers?: Record<string, string>;
  requestBody?: string;
  responseBody?: string;
  error?: string;
  warnings?: string[];
};

export type InspectorResponse = {
  status: string;
  requests: InspectorRequest[];
  totalRecorded: number;
  errorCount: number;
};

export async function fetchInspectorRequests(params?: {
  limit?: number;
  service?: string;
  status?: string;
  search?: string;
}): Promise<InspectorResponse> {
  const q = new URLSearchParams();
  if (params?.limit) q.set('limit', String(params.limit));
  if (params?.service && params.service !== 'all') q.set('service', params.service);
  if (params?.status && params.status !== 'all') q.set('status', params.status);
  if (params?.search) q.set('search', params.search);

  const queryStr = q.toString();
  const url = queryStr ? `/_simulith/v1/inspector/requests?${queryStr}` : '/_simulith/v1/inspector/requests';
  const res = await fetch(url);
  return parseJSON<InspectorResponse>(res);
}

export async function clearInspectorRequests(): Promise<AdminAction> {
  const res = await fetch('/_simulith/v1/inspector/clear', { method: 'POST' });
  return parseJSON<AdminAction>(res);
}
