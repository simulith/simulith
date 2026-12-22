import { useCallback, useEffect, useMemo, useState } from 'react';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
import {
  ActionButton,
  ClickableRow,
  ConfirmDialog,
  ConsoleSelect,
  DataTable,
  DataTableBody,
  DataTableHead,
  EmptyState,
  Field,
  FormDialog,
  FormSection,
  Notice,
  PageHeader,
  Panel,
  SearchInput,
  StatusBadge,
  Tabs,
} from '@/components/console-ui';
import {
  createSecurityGroup,
  createSubnet,
  createVpc,
  deleteSecurityGroup,
  deleteSubnet,
  deleteVpc,
  formatIpPermission,
  isValidIpv4Cidr,
  listSecurityGroups,
  listSubnets,
  listVpcs,
  type SecurityGroupSummary,
  type SubnetSummary,
  type VpcSummary,
} from '../services/vpc';

type DialogMode = '' | 'vpc' | 'subnet' | 'sg' | 'network';

const AZ_OPTIONS = ['us-east-1a', 'us-east-1b', 'us-east-1c'];

function suggestedSubnetCidr(vpc: VpcSummary | null, subnetCount: number): string {
  const base = vpc?.cidr?.split('.').slice(0, 2).join('.') ?? '10.0.0';
  return `${base}.${subnetCount + 10}.0/24`;
}

function ingressSummary(sg: SecurityGroupSummary): string {
  if (sg.ingress.length === 0) return '—';
  return sg.ingress.map(formatIpPermission).join('; ');
}

function egressSummary(sg: SecurityGroupSummary): string {
  if (sg.egress.length === 0) return '—';
  return sg.egress.map(formatIpPermission).join('; ');
}

export default function VPCPage() {
  const [vpcs, setVpcs] = useState<VpcSummary[]>([]);
  const [filter, setFilter] = useState('');
  const [selectedVpcId, setSelectedVpcId] = useState('');
  const [subnets, setSubnets] = useState<SubnetSummary[]>([]);
  const [securityGroups, setSecurityGroups] = useState<SecurityGroupSummary[]>([]);
  const [tab, setTab] = useState('Subnets');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [formErr, setFormErr] = useState('');
  const [dlg, setDlg] = useState<DialogMode>('');
  const [confirm, setConfirm] = useState<null | { title: string; run: () => void }>(null);

  const [formName, setFormName] = useState('');
  const [formCidr, setFormCidr] = useState('10.1.0.0/16');
  const [formAz, setFormAz] = useState('us-east-1a');
  const [formIngress, setFormIngress] = useState('TCP 443 from 0.0.0.0/0');
  const [formEgress, setFormEgress] = useState('All traffic to 0.0.0.0/0');
  const [formSubnetName, setFormSubnetName] = useState('');
  const [formIncludeSg, setFormIncludeSg] = useState(true);
  const [formSgName, setFormSgName] = useState('');

  const filteredVpcs = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return vpcs;
    return vpcs.filter(
      (v) =>
        v.id.toLowerCase().includes(q) ||
        (v.name ?? '').toLowerCase().includes(q) ||
        (v.cidr ?? '').toLowerCase().includes(q),
    );
  }, [vpcs, filter]);

  const selectedVpc = vpcs.find((v) => v.id === selectedVpcId) ?? null;
  const vpcLabel = selectedVpc?.name || selectedVpc?.id || '';

  const loadVpcs = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const listed = await listVpcs();
      setVpcs(listed);
      if (listed.length > 0 && !listed.some((v) => v.id === selectedVpcId)) {
        setSelectedVpcId(listed[0]!.id);
      }
      if (listed.length === 0) {
        setSelectedVpcId('');
        setSubnets([]);
        setSecurityGroups([]);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list VPCs');
      setVpcs([]);
    } finally {
      setLoading(false);
    }
  }, [selectedVpcId]);

  const reloadVpcChildren = useCallback(async (vpcId: string) => {
    const [sn, sg] = await Promise.all([listSubnets(vpcId), listSecurityGroups(vpcId)]);
    setSubnets(sn);
    setSecurityGroups(sg);
  }, []);

  useEffect(() => {
    void loadVpcs();
  }, [loadVpcs]);

  useEffect(() => {
    if (!selectedVpcId) {
      setSubnets([]);
      setSecurityGroups([]);
      return;
    }
    void (async () => {
      setLoading(true);
      setError(null);
      try {
        await reloadVpcChildren(selectedVpcId);
      } catch (err) {
        setSubnets([]);
        setSecurityGroups([]);
        setError(err instanceof Error ? err.message : 'Failed to load VPC resources');
      } finally {
        setLoading(false);
      }
    })();
  }, [selectedVpcId, reloadVpcChildren]);

  function openDialog(mode: DialogMode) {
    setFormErr('');
    setDlg(mode);
    if (mode === 'vpc') {
      setFormName('');
      setFormCidr('10.1.0.0/16');
    } else if (mode === 'subnet') {
      setFormName('');
      setFormCidr(suggestedSubnetCidr(selectedVpc, subnets.length));
      setFormAz('us-east-1a');
    } else if (mode === 'sg') {
      setFormName('');
      setFormIngress('TCP 443 from 0.0.0.0/0');
      setFormEgress('All traffic to 0.0.0.0/0');
    } else if (mode === 'network') {
      setFormName('');
      setFormCidr('10.1.0.0/16');
      setFormSubnetName('');
      setFormAz('us-east-1a');
      setFormIncludeSg(true);
      setFormSgName('');
      setFormIngress('TCP 443 from 0.0.0.0/0');
      setFormEgress('All traffic to 0.0.0.0/0');
    }
  }

  async function handleDialogSubmit(): Promise<boolean> {
    setFormErr('');
    if (!formName.trim()) {
      setFormErr('Name tag is required.');
      return false;
    }

    if (dlg === 'network') {
      if (!isValidIpv4Cidr(formCidr)) {
        setFormErr('Enter an IPv4 CIDR between /16 and /28, e.g. 10.0.1.0/24.');
        return false;
      }
      const vpcName = formName.trim();
      const subnetName = (formSubnetName.trim() || `${vpcName}-subnet`).trim();
      const subnetCidr = suggestedSubnetCidr(
        { id: '', cidr: formCidr.trim() },
        0,
      );
      if (!isValidIpv4Cidr(subnetCidr)) {
        setFormErr('Subnet CIDR is invalid for this VPC block.');
        return false;
      }
      if (formIncludeSg && !formSgName.trim() && !vpcName) {
        setFormErr('Security group name or VPC name is required when including a security group.');
        return false;
      }
      const sgName = (formSgName.trim() || `${vpcName}-sg`).trim();
      setLoading(true);
      try {
        const vpcId = await createVpc(formCidr, vpcName);
        await createSubnet(vpcId, subnetCidr, formAz, subnetName);
        if (formIncludeSg) {
          await createSecurityGroup(vpcId, sgName, formIngress, formEgress);
        }
        toast.success(
          `Network created (${vpcId} + subnet${formIncludeSg ? ' + security group' : ''})`,
        );
        setSelectedVpcId(vpcId);
        await loadVpcs();
        await reloadVpcChildren(vpcId);
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'Create network failed');
        return false;
      } finally {
        setLoading(false);
      }
    }

    if (dlg === 'vpc') {
      if (!isValidIpv4Cidr(formCidr)) {
        setFormErr('Enter an IPv4 CIDR between /16 and /28, e.g. 10.0.1.0/24.');
        return false;
      }
      setLoading(true);
      try {
        const id = await createVpc(formCidr, formName.trim());
        toast.success(`VPC ${id} created`);
        setSelectedVpcId(id);
        await loadVpcs();
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'CreateVpc failed');
        return false;
      } finally {
        setLoading(false);
      }
    }

    if (dlg === 'subnet' && selectedVpcId) {
      if (!isValidIpv4Cidr(formCidr)) {
        setFormErr('Enter an IPv4 CIDR between /16 and /28, e.g. 10.0.1.0/24.');
        return false;
      }
      if (subnets.some((s) => s.cidr === formCidr.trim())) {
        setFormErr('CIDR conflicts with an existing subnet.');
        return false;
      }
      setLoading(true);
      try {
        await createSubnet(selectedVpcId, formCidr, formAz, formName.trim());
        toast.success('Subnet created');
        await reloadVpcChildren(selectedVpcId);
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'CreateSubnet failed');
        return false;
      } finally {
        setLoading(false);
      }
    }

    if (dlg === 'sg' && selectedVpcId) {
      if (securityGroups.some((g) => g.name === formName.trim())) {
        setFormErr('Security group name already exists in this VPC.');
        return false;
      }
      setLoading(true);
      try {
        await createSecurityGroup(selectedVpcId, formName.trim(), formIngress, formEgress);
        toast.success('Security group created');
        await reloadVpcChildren(selectedVpcId);
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'CreateSecurityGroup failed');
        return false;
      } finally {
        setLoading(false);
      }
    }

    return false;
  }

  const dialogTitle =
    dlg === 'network'
      ? 'Create network'
      : dlg === 'vpc'
        ? 'Create VPC'
        : dlg === 'subnet'
          ? 'Create subnet'
          : dlg === 'sg'
            ? 'Create security group'
            : '';

  return (
    <>
      <PageHeader
        title="VPC"
        description="Create and manage local networks, subnets, and security groups."
        actions={
          <div className="inline-actions">
            <ActionButton action="create" disabled={loading} onClick={() => openDialog('network')}>
              Create network
            </ActionButton>
            <ActionButton action="create" disabled={loading} onClick={() => openDialog('vpc')}>
              Create VPC
            </ActionButton>
            <ActionButton action="refresh" disabled={loading} onClick={() => void loadVpcs()}>
              Refresh
            </ActionButton>
          </div>
        }
      />

      <Notice warning>
        Metadata-only networking — Simulith does not emulate real ENI/hypervisor traffic. Create resources here
        or via <code>examples/terraform/vpc/network-min</code>.
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <Panel title="Your VPCs" actions={<span className="count">{filteredVpcs.length}</span>}>
        <SearchInput value={filter} onChange={setFilter} placeholder="Filter VPCs…" />
        {filteredVpcs.length ? (
          <div className="table-scroll mt-2.5">
            <DataTable>
              <DataTableHead>
                <tr>
                  <th>Name</th>
                  <th>VPC ID</th>
                  <th>State</th>
                  <th>IPv4 CIDR</th>
                  <th>Subnets</th>
                  <th aria-label="Actions" />
                </tr>
              </DataTableHead>
              <DataTableBody>
                {filteredVpcs.map((vpc) => {
                  const subnetCount =
                    vpc.id === selectedVpcId ? subnets.length : undefined;
                  return (
                    <ClickableRow
                      key={vpc.id}
                      selected={vpc.id === selectedVpcId}
                      onSelect={() => setSelectedVpcId(vpc.id)}
                    >
                      <td>{vpc.name || '—'}</td>
                      <td>
                        <code>{vpc.id}</code>
                      </td>
                      <td>
                        <StatusBadge tone={vpc.state === 'available' ? 'ok' : 'neutral'}>
                          {vpc.state ?? '—'}
                        </StatusBadge>
                      </td>
                      <td>
                        <code>{vpc.cidr ?? '—'}</code>
                      </td>
                      <td>{vpc.id === selectedVpcId ? subnetCount : '—'}</td>
                      <td onClick={(e) => e.stopPropagation()}>
                        <ActionButton
                          action="delete"
                          iconOnly
                          title="Delete VPC"
                          aria-label="Delete VPC"
                          disabled={loading}
                          onClick={() =>
                            setConfirm({
                              title: `Delete VPC ${vpc.name || vpc.id}?`,
                              run: () => {
                                void (async () => {
                                  setLoading(true);
                                  try {
                                    await deleteVpc(vpc.id);
                                    toast.success('VPC deleted');
                                    if (selectedVpcId === vpc.id) setSelectedVpcId('');
                                    await loadVpcs();
                                  } catch (err) {
                                    setError(err instanceof Error ? err.message : 'DeleteVpc failed');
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
                    </ClickableRow>
                  );
                })}
              </DataTableBody>
            </DataTable>
          </div>
        ) : (
          <EmptyState resource="VPCs" action="Use Create VPC to add a network." />
        )}
      </Panel>

      {selectedVpc && (
        <>
          <Tabs tabs={['Subnets', 'Security groups']} active={tab} onChange={setTab} />

          {tab === 'Subnets' && (
            <Panel
              title={`Subnets in ${vpcLabel}`}
              actions={
                <ActionButton action="create" disabled={loading} onClick={() => openDialog('subnet')}>
                  Create subnet
                </ActionButton>
              }
            >
              {subnets.length ? (
                <div className="table-scroll">
                  <DataTable>
                    <DataTableHead>
                      <tr>
                        <th>Name</th>
                        <th>Subnet ID</th>
                        <th>IPv4 CIDR</th>
                        <th>Availability Zone</th>
                        <th aria-label="Actions" />
                      </tr>
                    </DataTableHead>
                    <DataTableBody>
                      {subnets.map((s) => (
                        <tr key={s.id}>
                          <td>{s.name || '—'}</td>
                          <td>
                            <code>{s.id}</code>
                          </td>
                          <td>
                            <code>{s.cidr ?? '—'}</code>
                          </td>
                          <td>{s.az ?? '—'}</td>
                          <td>
                            <ActionButton
                              action="delete"
                              iconOnly
                              title="Delete subnet"
                              aria-label="Delete subnet"
                              disabled={loading}
                              onClick={() =>
                                setConfirm({
                                  title: `Delete subnet ${s.name || s.id}?`,
                                  run: () => {
                                    void (async () => {
                                      setLoading(true);
                                      try {
                                        await deleteSubnet(s.id);
                                        toast.success('Subnet deleted');
                                        await reloadVpcChildren(selectedVpcId);
                                      } catch (err) {
                                        setError(err instanceof Error ? err.message : 'DeleteSubnet failed');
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
                <EmptyState resource="subnets" action="Create a subnet inside this VPC's CIDR." />
              )}
            </Panel>
          )}

          {tab === 'Security groups' && (
            <Panel
              title={`Security groups in ${vpcLabel}`}
              actions={
                <ActionButton action="create" disabled={loading} onClick={() => openDialog('sg')}>
                  Create security group
                </ActionButton>
              }
            >
              {securityGroups.length ? (
                <div className="table-scroll">
                  <DataTable>
                    <DataTableHead>
                      <tr>
                        <th>Name</th>
                        <th>Group ID</th>
                        <th>Inbound</th>
                        <th>Outbound</th>
                        <th aria-label="Actions" />
                      </tr>
                    </DataTableHead>
                    <DataTableBody>
                      {securityGroups.map((g) => (
                        <tr key={g.id}>
                          <td>
                            <code>{g.name ?? '—'}</code>
                          </td>
                          <td>
                            <code className="cell-value">{g.id}</code>
                          </td>
                          <td>{ingressSummary(g)}</td>
                          <td>{egressSummary(g)}</td>
                          <td>
                            {g.name !== 'default' && (
                              <ActionButton
                                action="delete"
                                iconOnly
                                title="Delete"
                                aria-label="Delete security group"
                                disabled={loading}
                                onClick={() =>
                                  setConfirm({
                                    title: `Delete security group ${g.name ?? g.id}?`,
                                    run: () => {
                                      void (async () => {
                                        setLoading(true);
                                        try {
                                          await deleteSecurityGroup(g.id);
                                          toast.success('Security group deleted');
                                          await reloadVpcChildren(selectedVpcId);
                                        } catch (err) {
                                          setError(
                                            err instanceof Error ? err.message : 'DeleteSecurityGroup failed',
                                          );
                                        } finally {
                                          setLoading(false);
                                          setConfirm(null);
                                        }
                                      })();
                                    },
                                  })
                                }
                              />
                            )}
                          </td>
                        </tr>
                      ))}
                    </DataTableBody>
                  </DataTable>
                </div>
              ) : (
                <EmptyState
                  resource="security groups"
                  action="Create a security group with inbound and outbound rules."
                />
              )}
            </Panel>
          )}
        </>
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
        submitLabel="Create"
        busy={loading}
        onSubmit={() => handleDialogSubmit()}
      >
        <FormSection title={dlg === 'network' ? 'VPC' : 'Resource'}>
          <Field fullWidth label="Name tag">
            <Input value={formName} onChange={(e) => setFormName(e.target.value)} />
          </Field>
          {dlg !== 'sg' && (
            <Field label="IPv4 CIDR block">
              <Input
                value={formCidr}
                onChange={(e) => setFormCidr(e.target.value)}
                className="font-mono"
              />
            </Field>
          )}
          {dlg === 'network' && (
            <>
              <Field fullWidth label="Subnet name (optional)">
                <Input
                  placeholder="Defaults to {vpc-name}-subnet"
                  value={formSubnetName}
                  onChange={(e) => setFormSubnetName(e.target.value)}
                />
              </Field>
              <Field label="Availability Zone">
                <ConsoleSelect value={formAz} onChange={(e) => setFormAz(e.target.value)}>
                  {AZ_OPTIONS.map((az) => (
                    <option key={az} value={az}>
                      {az}
                    </option>
                  ))}
                </ConsoleSelect>
              </Field>
            </>
          )}
          {dlg === 'subnet' && (
            <Field label="Availability Zone">
              <ConsoleSelect value={formAz} onChange={(e) => setFormAz(e.target.value)}>
                {AZ_OPTIONS.map((az) => (
                  <option key={az} value={az}>
                    {az}
                  </option>
                ))}
              </ConsoleSelect>
            </Field>
          )}
          {dlg === 'sg' && (
            <>
              <Field label="Inbound rules">
                <Input value={formIngress} onChange={(e) => setFormIngress(e.target.value)} />
              </Field>
              <Field label="Outbound rules">
                <Input value={formEgress} onChange={(e) => setFormEgress(e.target.value)} />
              </Field>
              <p className="text-xs text-muted-foreground">
                Rules are mapped to AuthorizeSecurityGroup* calls (e.g. &quot;TCP 443 from 0.0.0.0/0&quot; or
                &quot;All traffic to 0.0.0.0/0&quot;). Fine-grained edits use the CLI.
              </p>
            </>
          )}
        </FormSection>
        {dlg === 'network' && (
          <FormSection title="Security group (optional)">
            <Field label="Include default security group">
              <ConsoleSelect
                value={formIncludeSg ? 'yes' : 'no'}
                aria-label="Include security group"
                onChange={(e) => setFormIncludeSg(e.target.value === 'yes')}
              >
                <option value="yes">Yes</option>
                <option value="no">No</option>
              </ConsoleSelect>
            </Field>
            {formIncludeSg && (
              <>
                <Field fullWidth label="Security group name (optional)">
                  <Input
                    placeholder="Defaults to {vpc-name}-sg"
                    value={formSgName}
                    onChange={(e) => setFormSgName(e.target.value)}
                  />
                </Field>
                <Field label="Inbound rules">
                  <Input value={formIngress} onChange={(e) => setFormIngress(e.target.value)} />
                </Field>
                <Field label="Outbound rules">
                  <Input value={formEgress} onChange={(e) => setFormEgress(e.target.value)} />
                </Field>
              </>
            )}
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
        consequence="This removes it from the local runtime and cannot be undone."
        confirmLabel="Delete"
        tone="bad"
        busy={loading}
        onConfirm={() => confirm?.run()}
      />
    </>
  );
}
