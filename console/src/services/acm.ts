import {
  ACMClient,
  DeleteCertificateCommand,
  DescribeCertificateCommand,
  DomainValidation,
  ListCertificatesCommand,
  ListTagsForCertificateCommand,
  RequestCertificateCommand,
} from '@aws-sdk/client-acm';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new ACMClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type CertificateSummary = {
  certificateArn: string;
  domainName: string;
  status?: string;
};

export type DomainValidationOption = {
  domainName?: string;
  validationDomain?: string;
  validationStatus?: string;
  resourceRecordName?: string;
  resourceRecordType?: string;
  resourceRecordValue?: string;
};

export type CertificateDetail = {
  certificateArn: string;
  domainName: string;
  status?: string;
  type?: string;
  validationMethod?: string;
  subjectAlternativeNames?: string[];
  domainValidationOptions?: DomainValidationOption[];
  createdAt?: Date;
  issuedAt?: Date;
};

export type CertificateTag = {
  key: string;
  value: string;
};

function mapValidationOptions(options?: DomainValidation[]): DomainValidationOption[] {
  return (options ?? []).map((opt) => ({
    domainName: opt.DomainName,
    validationDomain: opt.ValidationDomain,
    validationStatus: opt.ValidationStatus,
    resourceRecordName: opt.ResourceRecord?.Name,
    resourceRecordType: opt.ResourceRecord?.Type,
    resourceRecordValue: opt.ResourceRecord?.Value,
  }));
}

export async function listCertificates(): Promise<CertificateSummary[]> {
  const out = await client.send(new ListCertificatesCommand({}));
  return (out.CertificateSummaryList ?? [])
    .map((cert) => ({
      certificateArn: cert.CertificateArn ?? '',
      domainName: cert.DomainName ?? '',
      status: cert.Status,
    }))
    .filter((cert) => cert.certificateArn !== '' && cert.domainName !== '')
    .sort((a, b) => a.domainName.localeCompare(b.domainName));
}

export async function describeCertificate(certificateArn: string): Promise<CertificateDetail> {
  const out = await client.send(new DescribeCertificateCommand({ CertificateArn: certificateArn }));
  const cert = out.Certificate;
  if (!cert?.CertificateArn || !cert.DomainName) {
    throw new Error('DescribeCertificate response missing CertificateArn/DomainName');
  }
  return {
    certificateArn: cert.CertificateArn,
    domainName: cert.DomainName,
    status: cert.Status,
    type: cert.Type,
    validationMethod: (cert as { ValidationMethod?: string }).ValidationMethod ?? cert.DomainValidationOptions?.[0]?.ValidationMethod,
    subjectAlternativeNames: cert.SubjectAlternativeNames,
    domainValidationOptions: mapValidationOptions(cert.DomainValidationOptions),
    createdAt: cert.CreatedAt,
    issuedAt: cert.IssuedAt,
  };
}

export async function requestCertificate(
  domainName: string,
  subjectAlternativeNames?: string[],
): Promise<CertificateSummary> {
  const trimmedDomain = domainName.trim();
  if (!trimmedDomain) {
    throw new Error('Domain name is required');
  }
  const sans = (subjectAlternativeNames ?? [])
    .map((name) => name.trim())
    .filter((name) => name !== '' && name !== trimmedDomain);
  const out = await client.send(
    new RequestCertificateCommand({
      DomainName: trimmedDomain,
      SubjectAlternativeNames: sans.length > 0 ? sans : undefined,
      ValidationMethod: 'DNS',
      IdempotencyToken: `console-${Date.now()}`,
    }),
  );
  if (!out.CertificateArn) {
    throw new Error('RequestCertificate response missing CertificateArn');
  }
  return {
    certificateArn: out.CertificateArn,
    domainName: trimmedDomain,
    status: 'PENDING_VALIDATION',
  };
}

export async function listTagsForCertificate(certificateArn: string): Promise<CertificateTag[]> {
  const arn = certificateArn.trim();
  if (!arn) {
    throw new Error('CertificateArn is required');
  }
  const out = await client.send(new ListTagsForCertificateCommand({ CertificateArn: arn }));
  return (out.Tags ?? [])
    .map((tag) => ({
      key: tag.Key ?? '',
      value: tag.Value ?? '',
    }))
    .filter((tag) => tag.key !== '')
    .sort((a, b) => a.key.localeCompare(b.key));
}

export async function deleteCertificate(certificateArn: string): Promise<void> {
  const arn = certificateArn.trim();
  if (!arn) {
    throw new Error('CertificateArn is required');
  }
  await client.send(new DeleteCertificateCommand({ CertificateArn: arn }));
}
