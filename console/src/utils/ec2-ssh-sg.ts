import type { IpPermission } from '@aws-sdk/client-ec2';

/** Mirrors runtime ec2.sshIngressAllowed — empty SG list or no ingress rules allows sidecar start. */
export function securityGroupIngressAllowsSSH(ingress: IpPermission[]): boolean {
  if (ingress.length === 0) {
    return true;
  }
  for (const rule of ingress) {
    if (ipPermissionAllowsSSH(rule)) {
      return true;
    }
  }
  return false;
}

function ipPermissionAllowsSSH(rule: IpPermission): boolean {
  const proto = (rule.IpProtocol ?? '').trim().toLowerCase();
  if (proto === '-1' || proto === 'all') {
    return true;
  }
  if (proto !== 'tcp') {
    return false;
  }
  const from = rule.FromPort ?? 0;
  const to = rule.ToPort ?? 0;
  if (from === 0 && to === 0) {
    return true;
  }
  return from <= 22 && to >= 22;
}

export const SSH_SIDEcarSgWarning =
  'security group ingress does not allow tcp/22 (required for SSH sidecar)';