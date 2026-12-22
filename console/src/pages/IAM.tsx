import { useCallback, useEffect, useMemo, useState } from 'react';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import {
  ActionButton,
  ClickableRow,
  CodeBlock,
  ConfirmDialog,
  ConsoleSelect,
  CopyField,
  DataTable,
  DataTableBody,
  DataTableHead,
  DetailField,
  EmptyState,
  Field,
  FormDialog,
  FormSection,
  Notice,
  PageHeader,
  Panel,
  Tabs,
} from '@/components/console-ui';
import {
  AWS_MANAGED_POLICIES,
  TRUST_SERVICE_OPTIONS,
  trustPolicyForService,
} from '../services/iam-managed-policies';
import {
  attachRolePolicy,
  createPolicy,
  createRdsProxyRoleBundle,
  createRole,
  deletePolicy,
  deleteRole,
  detachRolePolicy,
  getPolicyDetail,
  getRole,
  listAttachedRolePolicies,
  listRoles,
  trustedServiceFromAssumeDoc,
  updateRoleTrustPolicy,
  type AttachedPolicySummary,
  type PolicyDetail,
  type RoleSummary,
} from '../services/iam';

type TabId = 'Roles' | 'Users' | 'Policies';
type DialogMode = '' | 'role' | 'policy' | 'attach' | 'trust';

const DEFAULT_POLICY_DOC = JSON.stringify(
  {
    Version: '2012-10-17',
    Statement: [{ Effect: 'Allow', Action: ['s3:GetObject'], Resource: 'arn:aws:s3:::demo-bucket/*' }],
  },
  null,
  2,
);

export default function IAMPage() {
  const [tab, setTab] = useState<TabId>('Roles');
  const [roles, setRoles] = useState<RoleSummary[]>([]);
  const [selectedRoleName, setSelectedRoleName] = useState('');
  const [roleDetail, setRoleDetail] = useState<RoleSummary | null>(null);
  const [attached, setAttached] = useState<AttachedPolicySummary[]>([]);
  const [customPolicies, setCustomPolicies] = useState<PolicyDetail[]>([]);
  const [policyAttachCounts, setPolicyAttachCounts] = useState<Record<string, number>>({});
  const [selectedPolicyKey, setSelectedPolicyKey] = useState('');
  const [selectedPolicyDetail, setSelectedPolicyDetail] = useState<PolicyDetail | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [formErr, setFormErr] = useState('');
  const [dlg, setDlg] = useState<DialogMode>('');
  const [confirm, setConfirm] = useState<null | { title: string; consequence: string; run: () => void }>(
    null,
  );

  const [formName, setFormName] = useState('');
  const [formDescription, setFormDescription] = useState('');
  const [formService, setFormService] = useState('lambda');
  const [formPolicyArn, setFormPolicyArn] = useState('');
  const [formDoc, setFormDoc] = useState(DEFAULT_POLICY_DOC);

  const awsPolicyNames = useMemo(() => Object.keys(AWS_MANAGED_POLICIES).sort(), []);
  const customPolicyNames = useMemo(
    () => customPolicies.map((p) => p.policyName).sort(),
    [customPolicies],
  );
  const allPolicyNames = useMemo(
    () => [...awsPolicyNames, ...customPolicyNames],
    [awsPolicyNames, customPolicyNames],
  );

  const refreshPolicyCounts = useCallback(async (roleList: RoleSummary[]) => {
    const counts: Record<string, number> = {};
    for (const r of roleList) {
      try {
        const policies = await listAttachedRolePolicies(r.name);
        for (const p of policies) {
          counts[p.policyName] = (counts[p.policyName] ?? 0) + 1;
        }
      } catch {
        /* skip */
      }
    }
    setPolicyAttachCounts(counts);
  }, []);

  const loadRoles = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const list = await listRoles();
      setRoles(list);
      if (list.length > 0 && !list.some((r) => r.name === selectedRoleName)) {
        setSelectedRoleName(list[0]!.name);
      }
      await refreshPolicyCounts(list);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list roles');
      setRoles([]);
    } finally {
      setLoading(false);
    }
  }, [selectedRoleName, refreshPolicyCounts]);

  const loadRoleDetail = useCallback(async (roleName: string) => {
    if (!roleName) {
      setRoleDetail(null);
      setAttached([]);
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const [role, policies] = await Promise.all([
        getRole(roleName),
        listAttachedRolePolicies(roleName),
      ]);
      setRoleDetail(role);
      setAttached(policies);
      const details: PolicyDetail[] = [];
      for (const p of policies) {
        try {
          details.push(await getPolicyDetail(p.policyArn));
        } catch {
          /* skip */
        }
      }
      setCustomPolicies((prev) => {
        const byArn = new Map(prev.map((x) => [x.policyArn, x]));
        for (const d of details) byArn.set(d.policyArn, d);
        return [...byArn.values()].sort((a, b) => a.policyName.localeCompare(b.policyName));
      });
    } catch (err) {
      setRoleDetail(null);
      setAttached([]);
      setError(err instanceof Error ? err.message : 'Failed to load role');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadRoles();
  }, [loadRoles]);

  useEffect(() => {
    if (tab === 'Roles' && selectedRoleName) void loadRoleDetail(selectedRoleName);
  }, [tab, selectedRoleName, loadRoleDetail]);

  useEffect(() => {
    if (tab !== 'Policies') return;
    if (!selectedPolicyKey && allPolicyNames.length > 0) {
      setSelectedPolicyKey(`aws:${allPolicyNames[0]}`);
    }
  }, [tab, allPolicyNames, selectedPolicyKey]);

  useEffect(() => {
    if (tab !== 'Policies' || !selectedPolicyKey) {
      setSelectedPolicyDetail(null);
      return;
    }
    if (selectedPolicyKey.startsWith('aws:')) {
      setSelectedPolicyDetail(null);
      return;
    }
    const custom = customPolicies.find((p) => p.policyArn === selectedPolicyKey);
    if (custom) {
      setSelectedPolicyDetail(custom);
      return;
    }
    void (async () => {
      try {
        setSelectedPolicyDetail(await getPolicyDetail(selectedPolicyKey));
      } catch {
        setSelectedPolicyDetail(null);
      }
    })();
  }, [tab, selectedPolicyKey, customPolicies]);

  const selectedAwsPolicyName = selectedPolicyKey.startsWith('aws:')
    ? selectedPolicyKey.slice(4)
    : '';

  async function handleDialogSubmit(): Promise<boolean> {
    setFormErr('');
    const nameOk = /^[\w+=,.@-]{1,64}$/.test(formName.trim());

    if (dlg === 'role') {
      if (!nameOk || roles.some((r) => r.name === formName.trim())) {
        setFormErr('Enter a unique role name (letters, numbers, +=,.@_-).');
        return false;
      }
      setLoading(true);
      try {
        const role = await createRole(
          formName.trim(),
          trustPolicyForService(formService),
          formDescription.trim() || undefined,
        );
        if (formPolicyArn) await attachRolePolicy(role.name, formPolicyArn);
        toast.success(`Role ${role.name} created`);
        setSelectedRoleName(role.name);
        setTab('Roles');
        await loadRoles();
        await loadRoleDetail(role.name);
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'CreateRole failed');
        return false;
      } finally {
        setLoading(false);
      }
    }

    if (dlg === 'policy') {
      if (!nameOk || allPolicyNames.includes(formName.trim())) {
        setFormErr('Enter a unique policy name.');
        return false;
      }
      try {
        JSON.parse(formDoc);
      } catch {
        setFormErr('Policy document is not valid JSON.');
        return false;
      }
      if (!JSON.parse(formDoc)?.Statement) {
        setFormErr('Policy document needs a Statement.');
        return false;
      }
      setLoading(true);
      try {
        const policy = await createPolicy(
          formName.trim(),
          formDoc,
          formDescription.trim() || undefined,
        );
        setCustomPolicies((prev) => [...prev, policy].sort((a, b) => a.policyName.localeCompare(b.policyName)));
        setSelectedPolicyKey(policy.policyArn);
        setTab('Policies');
        toast.success(`Policy ${policy.policyName} created`);
        await loadRoles();
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'CreatePolicy failed');
        return false;
      } finally {
        setLoading(false);
      }
    }

    if (dlg === 'attach' && roleDetail) {
      if (!formPolicyArn) {
        setFormErr('Select a customer managed policy.');
        return false;
      }
      if (attached.some((p) => p.policyArn === formPolicyArn)) {
        setFormErr('Policy is already attached.');
        return false;
      }
      setLoading(true);
      try {
        await attachRolePolicy(roleDetail.name, formPolicyArn);
        toast.success('Policy attached');
        await loadRoleDetail(roleDetail.name);
        await loadRoles();
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'AttachRolePolicy failed');
        return false;
      } finally {
        setLoading(false);
      }
    }

    if (dlg === 'trust' && roleDetail) {
      try {
        const t = JSON.parse(formDoc);
        if (!t.Statement) throw new Error('missing Statement');
        setLoading(true);
        await updateRoleTrustPolicy(roleDetail.name, formDoc);
        toast.success('Trust policy updated');
        await loadRoleDetail(roleDetail.name);
        return true;
      } catch (err) {
        setFormErr(
          err instanceof Error && err.message === 'missing Statement'
            ? 'Trust policy must be valid JSON with a Statement.'
            : err instanceof Error
              ? err.message
              : 'Trust policy must be valid JSON with a Statement.',
        );
        return false;
      } finally {
        setLoading(false);
      }
    }

    return false;
  }

  function openCreate() {
    setFormErr('');
    if (tab === 'Roles') {
      setFormName('');
      setFormDescription('');
      setFormService('lambda');
      setFormPolicyArn('');
      setDlg('role');
    } else if (tab === 'Policies') {
      setFormName('');
      setFormDescription('');
      setFormDoc(DEFAULT_POLICY_DOC);
      setDlg('policy');
    }
  }

  async function handleRdsProxyBundle() {
    setLoading(true);
    setError(null);
    try {
      const { role } = await createRdsProxyRoleBundle('demo-rds-proxy-role', 'demo-rds-proxy-policy');
      toast.success('RDS Proxy role bundle created');
      setSelectedRoleName(role.name);
      setTab('Roles');
      await loadRoles();
      await loadRoleDetail(role.name);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Create bundle failed');
    } finally {
      setLoading(false);
    }
  }

  const dialogTitle =
    dlg === 'role'
      ? 'Create role'
      : dlg === 'policy'
        ? 'Create policy'
        : dlg === 'attach'
          ? `Attach policy to ${roleDetail?.name ?? ''}`
          : dlg === 'trust'
            ? 'Edit trust policy'
            : '';

  const dialogSubmit =
    dlg === 'attach' ? 'Attach' : dlg === 'trust' ? 'Update policy' : 'Create';

  return (
    <>
      <PageHeader
        title="IAM"
        description="Create and manage roles, users, and policies."
        actions={
          <div className="inline-actions flex-wrap">
            {tab === 'Roles' && !roles.some((r) => r.name === 'demo-rds-proxy-role') && (
              <ActionButton action="create" disabled={loading} onClick={() => void handleRdsProxyBundle()}>
                Create RDS Proxy role bundle
              </ActionButton>
            )}
            {tab !== 'Users' && (
              <ActionButton action="create" disabled={loading} onClick={openCreate}>
                {tab === 'Roles' ? 'Create role' : 'Create policy'}
              </ActionButton>
            )}
            <ActionButton action="refresh" disabled={loading} onClick={() => void loadRoles()}>
              Refresh
            </ActionButton>
          </div>
        }
      />

      <Notice warning>
        IAM metadata only — policy documents are not enforced against Secrets Manager or KMS at runtime. IAM
        users are not supported by the local runtime (Roles and customer managed policies are).
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <Tabs
        tabs={['Roles', 'Users', 'Policies']}
        active={tab}
        onChange={(t) => {
          setTab(t as TabId);
          setSelectedPolicyKey('');
        }}
      />

      <Panel
        title={tab}
        actions={
          <span className="count">
            {tab === 'Policies' ? allPolicyNames.length : tab === 'Roles' ? roles.length : 0}
          </span>
        }
      >
        {tab === 'Users' && (
          <EmptyState
            resource="users"
            action="Simulith IAM does not implement CreateUser yet. Use roles for Lambda, RDS Proxy, and Terraform green paths."
          />
        )}

        {tab === 'Policies' && (
          <div className="table-scroll">
            <DataTable>
              <DataTableHead>
                <tr>
                  <th>Policy name</th>
                  <th>Type</th>
                  <th>Attached to</th>
                </tr>
              </DataTableHead>
              <DataTableBody>
                {allPolicyNames.map((n) => {
                  const custom = customPolicies.find((p) => p.policyName === n);
                  const key = custom?.policyArn ?? `aws:${n}`;
                  return (
                    <ClickableRow
                      key={key}
                      selected={selectedPolicyKey === key}
                      onSelect={() => setSelectedPolicyKey(key)}
                    >
                      <td>
                        <code>{n}</code>
                      </td>
                      <td>{custom ? 'Customer managed' : 'AWS managed'}</td>
                      <td>{policyAttachCounts[n] ?? 0}</td>
                    </ClickableRow>
                  );
                })}
              </DataTableBody>
            </DataTable>
          </div>
        )}

        {tab === 'Roles' &&
          (roles.length ? (
            <div className="table-scroll">
              <DataTable>
                <DataTableHead>
                  <tr>
                    <th>Name</th>
                    <th>ARN</th>
                    <th>Trusted entity</th>
                  </tr>
                </DataTableHead>
                <DataTableBody>
                  {roles.map((r) => (
                    <ClickableRow
                      key={r.arn}
                      selected={r.name === selectedRoleName}
                      onSelect={() => setSelectedRoleName(r.name)}
                    >
                      <td>
                        <code>{r.name}</code>
                      </td>
                      <td>
                        <code className="cell-value">{r.arn}</code>
                      </td>
                      <td>{trustedServiceFromAssumeDoc(r.assumeRolePolicyDocument) ?? '—'}</td>
                    </ClickableRow>
                  ))}
                </DataTableBody>
              </DataTable>
            </div>
          ) : (
            <EmptyState resource="roles" action="Use Create role to add one." />
          ))}
      </Panel>

      {tab === 'Policies' && selectedPolicyKey && (
        <Panel
          title={selectedAwsPolicyName || selectedPolicyDetail?.policyName || 'Policy'}
          actions={
            selectedPolicyDetail ? (
              <ActionButton
                action="delete"
                iconOnly
                title="Delete policy"
                aria-label="Delete policy"
                disabled={loading || (policyAttachCounts[selectedPolicyDetail.policyName] ?? 0) > 0}
                onClick={() =>
                  setConfirm({
                    title: `Delete policy ${selectedPolicyDetail.policyName}?`,
                    consequence: 'The policy is detached from every role and user and deleted.',
                    run: () => {
                      void (async () => {
                        setLoading(true);
                        try {
                          await deletePolicy(selectedPolicyDetail.policyArn);
                          setCustomPolicies((prev) =>
                            prev.filter((p) => p.policyArn !== selectedPolicyDetail.policyArn),
                          );
                          setSelectedPolicyKey('');
                          toast.success('Policy deleted');
                          await loadRoles();
                        } catch (err) {
                          setError(err instanceof Error ? err.message : 'DeletePolicy failed');
                        } finally {
                          setLoading(false);
                          setConfirm(null);
                        }
                      })();
                    },
                  })
                }
              />
            ) : null
          }
        >
          <div className="detail-grid">
            <CopyField
              label="ARN"
              value={
                selectedPolicyDetail?.policyArn ??
                `arn:aws:iam::aws:policy/${selectedAwsPolicyName}`
              }
            />
          </div>
          <CodeBlock
            value={
              selectedPolicyDetail?.document
                ? selectedPolicyDetail.document
                : AWS_MANAGED_POLICIES[selectedAwsPolicyName] ?? {}
            }
          />
        </Panel>
      )}

      {tab === 'Roles' && roleDetail && (
        <Panel
          title={roleDetail.name}
          actions={
            <ActionButton
              action="delete"
              iconOnly
              title="Delete"
              aria-label="Delete role"
              disabled={loading || attached.length > 0}
              onClick={() =>
                setConfirm({
                  title: `Delete role ${roleDetail.name}?`,
                  consequence: 'Attached policies are detached and the identity is removed.',
                  run: () => {
                    void (async () => {
                      setLoading(true);
                      try {
                        await deleteRole(roleDetail.name);
                        toast.success('Deleted');
                        setSelectedRoleName('');
                        await loadRoles();
                      } catch (err) {
                        setError(err instanceof Error ? err.message : 'DeleteRole failed');
                      } finally {
                        setLoading(false);
                        setConfirm(null);
                      }
                    })();
                  },
                })
              }
            />
          }
        >
          <div className="detail-grid">
            <CopyField label="ARN" value={roleDetail.arn} />
            <DetailField label="Created">
              <code>{roleDetail.createDate ?? '—'}</code>
            </DetailField>
          </div>

          <div className="inline-actions">
            <strong>Permissions policies</strong>
            <ActionButton
              action="create"
              disabled={loading}
              onClick={() => {
                setFormPolicyArn('');
                setFormErr('');
                setDlg('attach');
              }}
            >
              Attach policies
            </ActionButton>
          </div>
          {attached.length ? (
            <div className="table-scroll">
              <DataTable>
                <DataTableBody>
                  {attached.map((p) => (
                    <tr key={p.policyArn}>
                      <td>
                        <code>{p.policyName}</code>
                      </td>
                      <td>{AWS_MANAGED_POLICIES[p.policyName] ? 'AWS managed' : 'Customer managed'}</td>
                      <td>
                        <ActionButton
                          action="remove"
                          iconOnly
                          aria-label="Detach"
                          disabled={loading}
                          onClick={() =>
                            setConfirm({
                              title: `Detach ${p.policyName}?`,
                              consequence: `Remove ${p.policyName} from ${roleDetail.name}.`,
                              run: () => {
                                void (async () => {
                                  setLoading(true);
                                  try {
                                    await detachRolePolicy(roleDetail.name, p.policyArn);
                                    toast.success(`${p.policyName} detached`);
                                    await loadRoleDetail(roleDetail.name);
                                    await loadRoles();
                                  } catch (err) {
                                    setError(err instanceof Error ? err.message : 'Detach failed');
                                  } finally {
                                    setLoading(false);
                                    setConfirm(null);
                                  }
                                })();
                              },
                            })
                          }
                        />
                      </td>
                    </tr>
                  ))}
                </DataTableBody>
              </DataTable>
            </div>
          ) : (
            <EmptyState resource="attached policies" action="Attach a policy to grant permissions." />
          )}

          <div className="inline-actions">
            <strong>Trust relationships</strong>
            <ActionButton
              action="edit"
              disabled={loading}
              onClick={() => {
                setFormDoc(roleDetail.assumeRolePolicyDocument ?? trustPolicyForService('lambda'));
                setFormErr('');
                setDlg('trust');
              }}
            >
              Edit trust policy
            </ActionButton>
          </div>
          <CodeBlock value={roleDetail.assumeRolePolicyDocument ?? {}} />
        </Panel>
      )}

      <FormDialog
        open={!!dlg}
        onOpenChange={(open) => {
          if (!open) {
            setDlg('');
            setFormErr('');
          }
        }}
        title={dialogTitle}
        submitLabel={dialogSubmit}
        busy={loading}
        onSubmit={() => handleDialogSubmit()}
      >
        {(dlg === 'role' || dlg === 'policy') && (
          <FormSection title="Identity">
            <Field fullWidth label="Name">
              <Input value={formName} onChange={(e) => setFormName(e.target.value)} className="font-mono" />
            </Field>
          </FormSection>
        )}

        {dlg === 'role' && (
          <FormSection title="Trust">
            <Field label="Trusted AWS service">
              <ConsoleSelect value={formService} onChange={(e) => setFormService(e.target.value)}>
                {TRUST_SERVICE_OPTIONS.map((s) => (
                  <option key={s} value={s}>
                    {s}
                  </option>
                ))}
              </ConsoleSelect>
            </Field>
            <Field fullWidth label="Description">
              <Input value={formDescription} onChange={(e) => setFormDescription(e.target.value)} />
            </Field>
            <Field fullWidth label="Permissions policy (optional)">
              <ConsoleSelect value={formPolicyArn} onChange={(e) => setFormPolicyArn(e.target.value)}>
                <option value="">None</option>
                {customPolicies.map((p) => (
                  <option key={p.policyArn} value={p.policyArn}>
                    {p.policyName}
                  </option>
                ))}
              </ConsoleSelect>
            </Field>
          </FormSection>
        )}

        {dlg === 'policy' && (
          <FormSection title="Document">
            <Field fullWidth label="Description">
              <Input value={formDescription} onChange={(e) => setFormDescription(e.target.value)} />
            </Field>
            <Field fullWidth label="Policy document (JSON)">
              <Textarea
                rows={9}
                className="font-mono text-sm"
                value={formDoc}
                onChange={(e) => setFormDoc(e.target.value)}
              />
            </Field>
          </FormSection>
        )}

        {dlg === 'attach' && (
          <FormSection title="Attach">
            <Field fullWidth label="Customer managed policy">
              <ConsoleSelect value={formPolicyArn} onChange={(e) => setFormPolicyArn(e.target.value)}>
                <option value="">Select policy</option>
                {customPolicies.map((p) => (
                  <option key={p.policyArn} value={p.policyArn}>
                    {p.policyName}
                  </option>
                ))}
              </ConsoleSelect>
            </Field>
            <p className="text-xs text-muted-foreground">
              AWS managed policies are shown for reference on the Policies tab; attach customer managed policies
              created in this runtime.
            </p>
          </FormSection>
        )}

        {dlg === 'trust' && (
          <FormSection title="Trust policy">
            <Field fullWidth label="Policy document (JSON)">
              <Textarea
                rows={9}
                className="font-mono text-sm"
                value={formDoc}
                onChange={(e) => setFormDoc(e.target.value)}
              />
            </Field>
          </FormSection>
        )}

        {formErr ? <div className="inline-error">{formErr}</div> : null}
      </FormDialog>

      <ConfirmDialog
        open={confirm != null}
        onOpenChange={(open) => {
          if (!open) setConfirm(null);
        }}
        title={confirm?.title ?? ''}
        consequence={confirm?.consequence ?? ''}
        confirmLabel="Delete"
        tone="bad"
        busy={loading}
        onConfirm={() => confirm?.run()}
      />
    </>
  );
}
