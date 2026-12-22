import {
  CreateTemplateCommand,
  DeleteIdentityCommand,
  DeleteTemplateCommand,
  GetIdentityVerificationAttributesCommand,
  GetTemplateCommand,
  ListIdentitiesCommand,
  ListTemplatesCommand,
  UpdateTemplateCommand,
  SendEmailCommand,
  SendTemplatedEmailCommand,
  SESClient,
  VerifyEmailIdentityCommand,
} from '@aws-sdk/client-ses';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new SESClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type SESIdentity = {
  identity: string;
  verificationStatus?: string;
};

export type SESTemplateSummary = {
  name: string;
  createdTimestamp?: string;
};

export async function listIdentities(): Promise<string[]> {
  const out = await client.send(new ListIdentitiesCommand({ IdentityType: 'EmailAddress' }));
  return (out.Identities ?? []).slice().sort((a, b) => a.localeCompare(b));
}

export async function getIdentityVerification(
  identities: string[],
): Promise<Record<string, string>> {
  if (identities.length === 0) return {};
  const out = await client.send(
    new GetIdentityVerificationAttributesCommand({ Identities: identities }),
  );
  const map: Record<string, string> = {};
  for (const [id, attrs] of Object.entries(out.VerificationAttributes ?? {})) {
    map[id] = attrs.VerificationStatus ?? 'Unknown';
  }
  return map;
}

export async function sendEmail(input: {
  source: string;
  toAddresses: string[];
  subject: string;
  textBody?: string;
  htmlBody?: string;
}): Promise<string> {
  const messageBody: {
    Text?: { Data: string; Charset: string };
    Html?: { Data: string; Charset: string };
  } = {};
  if (input.textBody) {
    messageBody.Text = { Data: input.textBody, Charset: 'UTF-8' };
  }
  if (input.htmlBody) {
    messageBody.Html = { Data: input.htmlBody, Charset: 'UTF-8' };
  }
  if (!messageBody.Text && !messageBody.Html) {
    messageBody.Text = { Data: '(empty)', Charset: 'UTF-8' };
  }
  const out = await client.send(
    new SendEmailCommand({
      Source: input.source,
      Destination: { ToAddresses: input.toAddresses },
      Message: {
        Subject: { Data: input.subject, Charset: 'UTF-8' },
        Body: messageBody,
      },
    }),
  );
  if (!out.MessageId) {
    throw new Error('SendEmail did not return a MessageId');
  }
  return out.MessageId;
}

export async function sendTemplatedEmail(input: {
  source: string;
  toAddresses: string[];
  template: string;
  templateDataJson: string;
}): Promise<string> {
  const out = await client.send(
    new SendTemplatedEmailCommand({
      Source: input.source,
      Destination: { ToAddresses: input.toAddresses },
      Template: input.template,
      TemplateData: input.templateDataJson,
    }),
  );
  if (!out.MessageId) {
    throw new Error('SendTemplatedEmail did not return a MessageId');
  }
  return out.MessageId;
}

export async function verifyEmailIdentity(emailAddress: string): Promise<void> {
  await client.send(new VerifyEmailIdentityCommand({ EmailAddress: emailAddress }));
}

export async function deleteIdentity(identity: string): Promise<void> {
  await client.send(new DeleteIdentityCommand({ Identity: identity }));
}

export type CreateTemplateInput = {
  templateName: string;
  subjectPart: string;
  textPart?: string;
  htmlPart?: string;
};

export async function createTemplate(input: CreateTemplateInput): Promise<void> {
  await client.send(
    new CreateTemplateCommand({
      Template: {
        TemplateName: input.templateName,
        SubjectPart: input.subjectPart,
        TextPart: input.textPart,
        HtmlPart: input.htmlPart,
      },
    }),
  );
}

export async function getTemplate(templateName: string): Promise<{
  subjectPart: string;
  textPart?: string;
  htmlPart?: string;
}> {
  const out = await client.send(new GetTemplateCommand({ TemplateName: templateName }));
  const t = out.Template;
  if (!t?.TemplateName) {
    throw new Error(`Template ${templateName} not found`);
  }
  return {
    subjectPart: t.SubjectPart ?? '',
    textPart: t.TextPart,
    htmlPart: t.HtmlPart,
  };
}

export async function updateTemplate(input: CreateTemplateInput): Promise<void> {
  await client.send(
    new UpdateTemplateCommand({
      Template: {
        TemplateName: input.templateName,
        SubjectPart: input.subjectPart,
        TextPart: input.textPart,
        HtmlPart: input.htmlPart,
      },
    }),
  );
}

export async function deleteTemplate(templateName: string): Promise<void> {
  await client.send(new DeleteTemplateCommand({ TemplateName: templateName }));
}

export async function listTemplates(): Promise<SESTemplateSummary[]> {
  const out = await client.send(new ListTemplatesCommand({ MaxItems: 100 }));
  return (out.TemplatesMetadata ?? [])
    .map((t) => ({
      name: t.Name ?? '',
      createdTimestamp:
        t.CreatedTimestamp instanceof Date
          ? t.CreatedTimestamp.toISOString()
          : t.CreatedTimestamp
            ? String(t.CreatedTimestamp)
            : undefined,
    }))
    .filter((t) => t.name !== '')
    .sort((a, b) => a.name.localeCompare(b.name));
}
