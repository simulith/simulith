import { useCallback, useEffect, useMemo, useState } from 'react';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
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
  SearchInput,
  StatusBadge,
  Tabs,
} from '@/components/console-ui';
import {
  attachVolume,
  createVolume,
  deleteVolume,
  detachVolume,
  listInstances,
  listVolumes,
  runInstances,
  terminateInstances,
  type InstanceSummary,
  type VolumeSummary,
} from '../services/ec2-compute';
import {
  fakeFingerprint,
  fakePrivateKeyMaterial,
  loadEC2LocalState,
  newKeyPairId,
  saveEC2LocalState,
  type EC2KeyPairRecord,
  type EC2LocalState,
} from '../services/ec2-local';
import {
  listSecurityGroups,
  listSubnets,
  listVpcs,
  type SecurityGroupSummary,
  type SubnetSummary,
} from '../services/vpc';
import {
  securityGroupIngressAllowsSSH,
  SSH_SIDEcarSgWarning,
} from '../utils/ec2-ssh-sg';

const AMIS = [
  'ami-0simulith-al2023',
  'ami-0simulith-ubuntu24',
  'ami-0simulith-debian12',
  'ami-0simulith-win2022',
];

const INSTANCE_TYPES = ['t3.nano', 't3.micro', 't3.small', 't3.medium', 'm7i.large', 'c7i.large'];

type DialogKind = '' | 'launch' | 'key' | 'volume' | 'attach';
type MainTab = 'Instances' | 'EBS volumes' | 'Key pairs';

type ConfirmSpec = {
  title: string;
  consequence: string;
  confirmLabel: string;
  tone?: 'warn' | 'bad' | 'ok';
  run: () => void;
};

function stateTone(state: string): 'ok' | 'warn' | 'bad' | 'neutral' {
  if (state === 'running') return 'ok';
  if (state === 'terminated') return 'bad';
  if (state === 'stopped') return 'neutral';
  return 'warn';
}

function subnetLabel(subnet: SubnetSummary): string {
  return subnet.name ? `${subnet.name} (${subnet.id})` : subnet.id;
}

export default function EC2Page() {
  const [tab, setTab] = useState<MainTab>('Instances');
  const [local, setLocal] = useState<EC2LocalState>(() => loadEC2LocalState());
  const [instances, setInstances] = useState<InstanceSummary[]>([]);
  const [volumes, setVolumes] = useState<VolumeSummary[]>([]);
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [selectedId, setSelectedId] = useState('');
  const [selectedVolumeId, setSelectedVolumeId] = useState('');
  const [filter, setFilter] = useState('');
  const [dialog, setDialog] = useState<DialogKind>('');
  const [formError, setFormError] = useState('');
  const [confirm, setConfirm] = useState<ConfirmSpec | null>(null);
  const [newKeyMaterial, setNewKeyMaterial] = useState<string | null>(null);

  const [, setVpcId] = useState('');
  const [subnets, setSubnets] = useState<SubnetSummary[]>([]);
  const [securityGroups, setSecurityGroups] = useState<SecurityGroupSummary[]>([]);
  const [networkLoading, setNetworkLoading] = useState(false);

  const [launchName, setLaunchName] = useState('');
  const [launchAmi, setLaunchAmi] = useState(AMIS[0]!);
  const [launchType, setLaunchType] = useState('t3.micro');
  const [launchKey, setLaunchKey] = useState('');
  const [launchSubnet, setLaunchSubnet] = useState('');
  const [launchSg, setLaunchSg] = useState('');
  const [launchCount, setLaunchCount] = useState('1');

  const [keyName, setKeyName] = useState('');
  const [keyType, setKeyType] = useState('ed25519');

  const [volumeSize, setVolumeSize] = useState('8');
  const [volumeAz, setVolumeAz] = useState('');
  const [attachInstanceId, setAttachInstanceId] = useState('');
  const [attachDevice, setAttachDevice] = useState('/dev/sdf');
  const [attachVolumeId, setAttachVolumeId] = useState('');

  const persist = useCallback((next: EC2LocalState) => {
    setLocal(next);
    saveEC2LocalState(next);
  }, []);

  const refreshCompute = useCallback(async () => {
    setLoading(true);
    setLoadError(null);
    try {
      const [inst, vol] = await Promise.all([listInstances(), listVolumes()]);
      setInstances(inst);
      setVolumes(vol);
    } catch (err) {
      setLoadError(err instanceof Error ? err.message : 'Failed to load EC2 resources');
      setInstances([]);
      setVolumes([]);
    } finally {
      setLoading(false);
    }
  }, []);

  const loadNetwork = useCallback(async () => {
    setNetworkLoading(true);
    try {
      const vpcs = await listVpcs();
      if (vpcs.length === 0) {
        setVpcId('');
        setSubnets([]);
        setSecurityGroups([]);
        return { subnets: [] as SubnetSummary[], securityGroups: [] as SecurityGroupSummary[] };
      }

      // Prefer a VPC that already has subnets (avoids picking an empty VPC when several exist).
      let vpcId = vpcs[0]!.id;
      let subnets: SubnetSummary[] = [];
      for (const vpc of vpcs) {
        const sn = await listSubnets(vpc.id);
        if (sn.length > subnets.length) {
          subnets = sn;
          vpcId = vpc.id;
        }
      }
      if (subnets.length === 0) {
        vpcId = vpcs[vpcs.length - 1]!.id;
        subnets = await listSubnets(vpcId);
      }

      const securityGroups = (await listSecurityGroups(vpcId)).sort((a, b) =>
        (a.name ?? a.id).localeCompare(b.name ?? b.id),
      );

      setVpcId(vpcId);
      setSubnets(subnets);
      setSecurityGroups(securityGroups);
      return { subnets, securityGroups };
    } catch {
      setVpcId('');
      setSubnets([]);
      setSecurityGroups([]);
      return { subnets: [] as SubnetSummary[], securityGroups: [] as SecurityGroupSummary[] };
    } finally {
      setNetworkLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadNetwork();
  }, [loadNetwork]);

  useEffect(() => {
    void refreshCompute();
  }, [refreshCompute]);

  const keyPairs = local.keyPairs;

  const shown = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return instances;
    return instances.filter((i) =>
      `${i.name ?? ''} ${i.id} ${i.state ?? ''} ${i.instanceType ?? ''}`.toLowerCase().includes(q),
    );
  }, [instances, filter]);

  const shownVolumes = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return volumes;
    return volumes.filter((v) =>
      `${v.id} ${v.state ?? ''} ${v.az ?? ''} ${v.attachedInstanceId ?? ''}`.toLowerCase().includes(q),
    );
  }, [volumes, filter]);

  const selected =
    instances.find((i) => i.id === selectedId) ?? shown[0] ?? null;

  const selectedVolume =
    volumes.find((v) => v.id === selectedVolumeId) ?? shownVolumes[0] ?? null;

  useEffect(() => {
    if (selected && selectedId !== selected.id) {
      setSelectedId(selected.id);
    }
  }, [selected, selectedId]);

  function defaultLaunchSecurityGroupId(groups: SecurityGroupSummary[]): string {
    const byName = groups.find((g) => g.name === 'demo-ec2-sg');
    if (byName && securityGroupIngressAllowsSSH(byName.ingress)) {
      return byName.id;
    }
    const withSsh = groups.find((g) => securityGroupIngressAllowsSSH(g.ingress));
    return withSsh?.id ?? '';
  }

  const launchSgBlocksSSH = useMemo(() => {
    if (!launchSg) {
      return false;
    }
    const sg = securityGroups.find((g) => g.id === launchSg);
    return sg ? !securityGroupIngressAllowsSSH(sg.ingress) : false;
  }, [launchSg, securityGroups]);

  async function openLaunchDialog() {
    setFormError('');
    const net = await loadNetwork();
    setLaunchName('');
    setLaunchAmi(AMIS[0]!);
    setLaunchType('t3.micro');
    setLaunchKey(keyPairs[0]?.name ?? '');
    setLaunchSubnet(net.subnets[0]?.id ?? '');
    setLaunchSg(defaultLaunchSecurityGroupId(net.securityGroups));
    setLaunchCount('1');
    setDialog('launch');
  }

  function openKeyDialog() {
    setFormError('');
    setKeyName('');
    setKeyType('ed25519');
    setNewKeyMaterial(null);
    setDialog('key');
  }

  function openVolumeDialog() {
    setFormError('');
    setVolumeSize('8');
    const az = subnets[0]?.az ?? '';
    setVolumeAz(az);
    setDialog('volume');
  }

  function openAttachDialog(volumeId: string) {
    setFormError('');
    setAttachVolumeId(volumeId);
    const candidates = instances.filter((i) => i.state !== 'terminated');
    setAttachInstanceId(candidates[0]?.id ?? '');
    setAttachDevice('/dev/sdf');
    setDialog('attach');
  }

  async function handleDialogSubmit(): Promise<boolean> {
    setFormError('');
    if (dialog === 'launch') {
      const name = launchName.trim();
      const count = Number(launchCount);
      if (!name) {
        setFormError('Enter a name tag.');
        return false;
      }
      if (!(count >= 1 && count <= 5)) {
        setFormError('Number of instances must be 1–5.');
        return false;
      }
      if (!launchSubnet.trim()) {
        setFormError('Select a subnet (create one under VPC first).');
        return false;
      }
      try {
        const ids = await runInstances({
          imageId: launchAmi,
          instanceType: launchType,
          count,
          subnetId: launchSubnet,
          securityGroupId: launchSg || undefined,
          keyName: launchKey || undefined,
          nameTag: count > 1 ? undefined : name,
        });
        await refreshCompute();
        if (ids[0]) setSelectedId(ids[0]);
        toast.success(`Launched ${ids.length} instance(s) via RunInstances`);
      } catch (err) {
        setFormError(err instanceof Error ? err.message : 'RunInstances failed');
        return false;
      }
      return true;
    }
    if (dialog === 'volume') {
      const size = Number(volumeSize);
      const az = volumeAz.trim();
      if (!(size >= 1 && size <= 16384)) {
        setFormError('Size must be 1–16384 GiB.');
        return false;
      }
      if (!az) {
        setFormError('Select an availability zone.');
        return false;
      }
      try {
        const id = await createVolume({ sizeGiB: size, availabilityZone: az, volumeType: 'gp3' });
        await refreshCompute();
        setSelectedVolumeId(id);
        toast.success(`Volume ${id} created`);
      } catch (err) {
        setFormError(err instanceof Error ? err.message : 'CreateVolume failed');
        return false;
      }
      return true;
    }
    if (dialog === 'attach') {
      const instanceId = attachInstanceId.trim();
      if (!attachVolumeId.trim()) {
        setFormError('No volume selected.');
        return false;
      }
      if (!instanceId) {
        setFormError('Select an instance.');
        return false;
      }
      try {
        await attachVolume({
          volumeId: attachVolumeId,
          instanceId,
          device: attachDevice.trim() || undefined,
        });
        await refreshCompute();
        setSelectedVolumeId(attachVolumeId);
        toast.success('Volume attached');
      } catch (err) {
        setFormError(err instanceof Error ? err.message : 'AttachVolume failed');
        return false;
      }
      return true;
    }
    if (dialog === 'key') {
      const name = keyName.trim();
      if (!/^[\w.-]{1,255}$/.test(name) || keyPairs.some((k) => k.name === name)) {
        setFormError('Enter a unique key pair name.');
        return false;
      }
      const record: EC2KeyPairRecord = {
        id: newKeyPairId(),
        name,
        keyType,
        fingerprint: fakeFingerprint(),
        created: new Date().toISOString(),
      };
      persist({ ...local, keyPairs: [...keyPairs, record] });
      setNewKeyMaterial(fakePrivateKeyMaterial());
      toast.success(`Key pair ${name} created`);
      return true;
    }
    return false;
  }

  const dialogTitle =
    dialog === 'launch'
      ? 'Launch instances'
      : dialog === 'key'
        ? 'Create key pair'
        : dialog === 'volume'
          ? 'Create volume'
          : dialog === 'attach'
            ? 'Attach volume'
            : '';

  const submitLabel =
    dialog === 'launch'
      ? 'Launch'
      : dialog === 'volume'
        ? 'Create'
        : dialog === 'attach'
          ? 'Attach'
          : 'Create';

  return (
    <>
      <PageHeader
        title="EC2"
        description="EC2 instance metadata and EBS volumes on the local runtime (no real VMs or block I/O)."
        actions={
          <>
            <ActionButton action="refresh" disabled={loading} onClick={() => void refreshCompute()}>
              Refresh
            </ActionButton>
            {tab === 'Instances' ? (
              <ActionButton
                action="create"
                disabled={networkLoading || loading}
                onClick={() => void openLaunchDialog()}
              >
                Launch instances
              </ActionButton>
            ) : tab === 'EBS volumes' ? (
              <ActionButton action="create" disabled={loading} onClick={openVolumeDialog}>
                Create volume
              </ActionButton>
            ) : (
              <ActionButton action="create" onClick={openKeyDialog}>
                Create key pair
              </ActionButton>
            )}
          </>
        }
      />

      {loadError && <Notice warning>{loadError}</Notice>}

      <Notice>
        Metadata-only compute: RunInstances / TerminateInstances and EBS Create/Describe/Delete use the
        Simulith runtime API. There is no SSH, start/stop, or real disk I/O.
      </Notice>

      <Tabs
        tabs={['Instances', 'EBS volumes', 'Key pairs']}
        active={tab}
        onChange={(next) => {
          setTab(next as MainTab);
          setSelectedId('');
          setSelectedVolumeId('');
        }}
      />

      {tab === 'Instances' && (
        <>
          <Panel
            title="Instances"
            actions={
              <SearchInput
                placeholder="Filter instances"
                value={filter}
                onChange={setFilter}
              />
            }
          >
            {shown.length ? (
              <DataTable>
                <DataTableHead>
                  <tr>
                    <th>Name</th>
                    <th>Instance ID</th>
                    <th>State</th>
                    <th>Type</th>
                    <th>Private IP</th>
                    <th>AZ</th>
                  </tr>
                </DataTableHead>
                <DataTableBody>
                  {shown.map((i) => (
                    <ClickableRow
                      key={i.id}
                      selected={i.id === selected?.id}
                      onSelect={() => setSelectedId(i.id)}
                    >
                      <td>{i.name ?? '—'}</td>
                      <td>
                        <code>{i.id}</code>
                      </td>
                      <td>
                        <StatusBadge tone={stateTone(i.state ?? '')}>{i.state ?? '—'}</StatusBadge>
                      </td>
                      <td>{i.instanceType ?? '—'}</td>
                      <td>
                        <code>{i.privateIp ?? '—'}</code>
                      </td>
                      <td>
                        <code>{i.az ?? '—'}</code>
                      </td>
                    </ClickableRow>
                  ))}
                </DataTableBody>
              </DataTable>
            ) : (
              <EmptyState
                resource="instances"
                action={
                  filter ? 'Clear the filter to see all instances.' : 'Use Launch instances to add one.'
                }
              />
            )}
          </Panel>

          {selected && (
            <Panel
              title={`${selected.name ?? selected.id} (${selected.id})`}
              actions={
                selected.state !== 'terminated' ? (
                  <ActionButton
                    action="delete"
                    onClick={() =>
                      setConfirm({
                        title: `Terminate ${selected.name ?? selected.id}?`,
                        consequence:
                          'TerminateInstances stops the SSH sidecar container and removes instance metadata.',
                        confirmLabel: 'Terminate',
                        run: () => {
                          void (async () => {
                            try {
                              await terminateInstances([selected.id]);
                              await refreshCompute();
                              toast.success('Instance terminated');
                            } catch (err) {
                              toast.error(err instanceof Error ? err.message : 'Terminate failed');
                            }
                          })();
                        },
                      })
                    }
                  >
                    Terminate
                  </ActionButton>
                ) : null
              }
            >
              <div className="detail-grid">
                {selected.id && <CopyField label="Instance ID" value={selected.id} />}
                <DetailField label="State">
                  <StatusBadge tone={stateTone(selected.state ?? '')}>{selected.state ?? '—'}</StatusBadge>
                </DetailField>
                <DetailField label="Instance type">
                  <code>{selected.instanceType ?? '—'}</code>
                </DetailField>
                <DetailField label="AMI">
                  <code>{selected.imageId ?? '—'}</code>
                </DetailField>
                <DetailField label="Key pair">
                  <code>{selected.keyName || '—'}</code>
                </DetailField>
                <DetailField label="VPC / subnet">
                  <code>
                    {selected.vpcId || '—'} / {selected.subnetId || '—'}
                  </code>
                </DetailField>
                {selected.privateIp && <CopyField label="Private IPv4" value={selected.privateIp} />}
                {selected.publicIp && selected.sshPort && (
                  <CopyField
                    label="SSH (local)"
                    value={`ssh -p ${selected.sshPort} ec2-user@${selected.publicIp}`}
                  />
                )}
                <DetailField label="Availability zone">
                  <code>{selected.az ?? '—'}</code>
                </DetailField>
              </div>
            </Panel>
          )}
        </>
      )}

      {tab === 'EBS volumes' && (
        <>
          <Panel
            title="EBS volumes"
            actions={
              <SearchInput placeholder="Filter volumes" value={filter} onChange={setFilter} />
            }
          >
            {shownVolumes.length ? (
              <DataTable>
                <DataTableHead>
                  <tr>
                    <th>Volume ID</th>
                    <th>State</th>
                    <th>Size (GiB)</th>
                    <th>Type</th>
                    <th>AZ</th>
                    <th>Attached instance</th>
                  </tr>
                </DataTableHead>
                <DataTableBody>
                  {shownVolumes.map((v) => (
                    <ClickableRow
                      key={v.id}
                      selected={v.id === selectedVolume?.id}
                      onSelect={() => setSelectedVolumeId(v.id)}
                    >
                      <td>
                        <code>{v.id}</code>
                      </td>
                      <td>
                        <StatusBadge tone={stateTone(v.state ?? '')}>{v.state ?? '—'}</StatusBadge>
                      </td>
                      <td>{v.sizeGiB ?? '—'}</td>
                      <td>{v.volumeType ?? '—'}</td>
                      <td>{v.az ?? '—'}</td>
                      <td>
                        <code>{v.attachedInstanceId ?? '—'}</code>
                      </td>
                    </ClickableRow>
                  ))}
                </DataTableBody>
              </DataTable>
            ) : (
              <EmptyState
                resource="volumes"
                action={filter ? 'Clear the filter.' : 'Create a volume or apply Terraform with aws_ebs_volume.'}
              />
            )}
          </Panel>

          {selectedVolume && (
            <Panel
              title={selectedVolume.id}
              actions={
                <span className="flex flex-wrap gap-2 items-center">
                  {!selectedVolume.attachedInstanceId && (
                    <>
                      <ActionButton
                        action="create"
                        disabled={!instances.some((i) => i.state !== 'terminated')}
                        onClick={() => openAttachDialog(selectedVolume.id)}
                      >
                        Attach
                      </ActionButton>
                      <ActionButton
                        action="delete"
                        onClick={() =>
                          setConfirm({
                            title: `Delete ${selectedVolume.id}?`,
                            consequence: 'DeleteVolume removes volume metadata (no block storage).',
                            confirmLabel: 'Delete',
                            run: () => {
                              void (async () => {
                                try {
                                  await deleteVolume(selectedVolume.id);
                                  await refreshCompute();
                                  setSelectedVolumeId('');
                                  toast.success('Volume deleted');
                                } catch (err) {
                                  toast.error(err instanceof Error ? err.message : 'DeleteVolume failed');
                                }
                              })();
                            },
                          })
                        }
                      >
                        Delete
                      </ActionButton>
                    </>
                  )}
                  {selectedVolume.attachedInstanceId && (
                    <ActionButton
                      action="remove"
                      onClick={() =>
                        setConfirm({
                          title: `Detach ${selectedVolume.id}?`,
                          consequence: 'DetachVolume clears attachment metadata only.',
                          confirmLabel: 'Detach',
                          tone: 'warn',
                          run: () => {
                            void (async () => {
                              try {
                                await detachVolume({
                                  volumeId: selectedVolume.id,
                                  instanceId: selectedVolume.attachedInstanceId!,
                                });
                                await refreshCompute();
                                toast.success('Volume detached');
                              } catch (err) {
                                toast.error(err instanceof Error ? err.message : 'DetachVolume failed');
                              }
                            })();
                          },
                        })
                      }
                    >
                      Detach
                    </ActionButton>
                  )}
                </span>
              }
            >
              <div className="detail-grid">
                <CopyField label="Volume ID" value={selectedVolume.id} />
                <DetailField label="State">
                  <StatusBadge tone={stateTone(selectedVolume.state ?? '')}>
                    {selectedVolume.state ?? '—'}
                  </StatusBadge>
                </DetailField>
                <DetailField label="Size">
                  <code>{selectedVolume.sizeGiB ?? '—'} GiB</code>
                </DetailField>
                <DetailField label="Type">
                  <code>{selectedVolume.volumeType ?? '—'}</code>
                </DetailField>
                <DetailField label="Availability zone">
                  <code>{selectedVolume.az ?? '—'}</code>
                </DetailField>
                {selectedVolume.attachedInstanceId && (
                  <DetailField label="Attachment">
                    <code>
                      {selectedVolume.attachedInstanceId} {selectedVolume.device ?? ''}
                    </code>
                  </DetailField>
                )}
              </div>
            </Panel>
          )}
        </>
      )}

      {tab === 'Key pairs' && (
        <>
          <Notice warning>
            Key pairs are stored in the browser only (demo). The Simulith runtime does not implement
            ImportKeyPair yet.
          </Notice>
          {newKeyMaterial && (
            <Panel title="Private key (shown once)">
              <Notice warning>
                Save this private key now; it cannot be retrieved again.
              </Notice>
              <CodeBlock value={newKeyMaterial} />
              <ActionButton action="confirm" onClick={() => setNewKeyMaterial(null)}>
                I saved it
              </ActionButton>
            </Panel>
          )}
          <Panel title="Key pairs" actions={<span className="count">{keyPairs.length}</span>}>
            {keyPairs.length ? (
              <DataTable>
                <DataTableHead>
                  <tr>
                    <th>Name</th>
                    <th>Type</th>
                    <th>Fingerprint</th>
                    <th>Used by</th>
                    <th />
                  </tr>
                </DataTableHead>
                <DataTableBody>
                  {keyPairs.map((k) => (
                    <tr key={k.id}>
                      <td>
                        <code>{k.name}</code>
                      </td>
                      <td>{k.keyType}</td>
                      <td>
                        <code>{k.fingerprint}</code>
                      </td>
                      <td>
                        {instances.filter((i) => i.keyName === k.name).length} instance(s)
                      </td>
                      <td>
                        <ActionButton
                          action="delete"
                          iconOnly
                          title="Delete key pair"
                          aria-label="Delete key pair"
                          onClick={() =>
                            setConfirm({
                              title: `Delete key pair ${k.name}?`,
                              consequence:
                                'The public key is removed; instances already using it keep working.',
                              confirmLabel: 'Delete',
                              run: () => {
                                persist({
                                  ...local,
                                  keyPairs: keyPairs.filter((x) => x.id !== k.id),
                                });
                                toast.success('Key pair deleted');
                              },
                            })
                          }
                        />
                      </td>
                    </tr>
                  ))}
                </DataTableBody>
              </DataTable>
            ) : (
              <EmptyState resource="key pairs" action="Use Create key pair to add one." />
            )}
          </Panel>
        </>
      )}

      <FormDialog
        open={Boolean(dialog)}
        onOpenChange={(open) => {
          if (!open) setDialog('');
        }}
        title={dialogTitle}
        submitLabel={submitLabel}
        onSubmit={() => handleDialogSubmit()}
      >
        {dialog === 'launch' && (
          <>
            <FormSection title="Name and tags">
              <Field fullWidth label="Name">
                <Input
                  value={launchName}
                  onChange={(e) => setLaunchName(e.target.value)}
                  placeholder="my-server"
                />
              </Field>
            </FormSection>
            <FormSection title="Application and OS image">
              <Field label="AMI">
                <ConsoleSelect
                  value={launchAmi}
                  aria-label="AMI"
                  onChange={(e) => setLaunchAmi(e.target.value)}
                >
                  {AMIS.map((ami) => (
                    <option key={ami} value={ami}>
                      {ami}
                    </option>
                  ))}
                </ConsoleSelect>
              </Field>
            </FormSection>
            <FormSection title="Instance configuration">
              <Field label="Instance type">
                <ConsoleSelect
                  value={launchType}
                  aria-label="Instance type"
                  onChange={(e) => setLaunchType(e.target.value)}
                >
                  {INSTANCE_TYPES.map((t) => (
                    <option key={t} value={t}>
                      {t}
                    </option>
                  ))}
                </ConsoleSelect>
              </Field>
              <Field label="Number of instances">
                <Input
                  type="number"
                  min={1}
                  max={5}
                  value={launchCount}
                  onChange={(e) => setLaunchCount(e.target.value)}
                />
              </Field>
            </FormSection>
            <FormSection title="Key pair (login)">
              <Field label="Key pair">
                <ConsoleSelect
                  value={launchKey}
                  aria-label="Key pair"
                  onChange={(e) => setLaunchKey(e.target.value)}
                >
                  <option value="">—</option>
                  {keyPairs.map((k) => (
                    <option key={k.id} value={k.name}>
                      {k.name}
                    </option>
                  ))}
                </ConsoleSelect>
              </Field>
            </FormSection>
            <FormSection title="Network settings">
              <Field label="Subnet">
                <ConsoleSelect
                  value={launchSubnet}
                  aria-label="Subnet"
                  disabled={subnets.length === 0}
                  onChange={(e) => setLaunchSubnet(e.target.value)}
                >
                  <option value="">—</option>
                  {subnets.map((s) => (
                    <option key={s.id} value={s.id}>
                      {subnetLabel(s)}
                    </option>
                  ))}
                </ConsoleSelect>
              </Field>
              <Field label="Security group">
                <ConsoleSelect
                  value={launchSg}
                  aria-label="Security group"
                  disabled={securityGroups.length === 0}
                  onChange={(e) => setLaunchSg(e.target.value)}
                >
                  <option value="">—</option>
                  {securityGroups.map((g) => (
                    <option key={g.id} value={g.id}>
                      {g.name ? `${g.name} (${g.id})` : g.id}
                    </option>
                  ))}
                </ConsoleSelect>
              </Field>
              {launchSgBlocksSSH && <Notice warning>{SSH_SIDEcarSgWarning}</Notice>}
            </FormSection>
          </>
        )}
        {dialog === 'attach' && (
          <>
            <FormSection title="Attachment">
              <Field label="Volume">
                <code>{attachVolumeId || '—'}</code>
              </Field>
              <Field label="Instance">
                <ConsoleSelect
                  value={attachInstanceId}
                  aria-label="Instance"
                  onChange={(e) => setAttachInstanceId(e.target.value)}
                >
                  {instances
                    .filter((i) => i.state !== 'terminated')
                    .map((i) => (
                      <option key={i.id} value={i.id}>
                        {i.name ? `${i.name} (${i.id})` : i.id}
                      </option>
                    ))}
                </ConsoleSelect>
              </Field>
              <Field label="Device name">
                <Input
                  value={attachDevice}
                  onChange={(e) => setAttachDevice(e.target.value)}
                  placeholder="/dev/sdf"
                />
              </Field>
            </FormSection>
          </>
        )}
        {dialog === 'volume' && (
          <>
            <FormSection title="Volume settings">
              <Field label="Size (GiB)">
                <Input
                  type="number"
                  min={1}
                  max={16384}
                  value={volumeSize}
                  onChange={(e) => setVolumeSize(e.target.value)}
                />
              </Field>
              <Field label="Availability zone">
                <ConsoleSelect
                  value={volumeAz}
                  aria-label="Availability zone"
                  onChange={(e) => setVolumeAz(e.target.value)}
                >
                  {[...new Set(subnets.map((s) => s.az).filter(Boolean))].map((az) => (
                    <option key={az} value={az}>
                      {az}
                    </option>
                  ))}
                </ConsoleSelect>
              </Field>
            </FormSection>
          </>
        )}
        {dialog === 'key' && (
          <>
            <FormSection title="Name and tags">
              <Field fullWidth label="Name">
                <Input value={keyName} onChange={(e) => setKeyName(e.target.value)} />
              </Field>
            </FormSection>
            <FormSection title="Key pair settings">
              <Field label="Key pair type">
                <ConsoleSelect
                  value={keyType}
                  aria-label="Key pair type"
                  onChange={(e) => setKeyType(e.target.value)}
                >
                  <option value="ed25519">ed25519</option>
                  <option value="rsa">rsa</option>
                </ConsoleSelect>
              </Field>
            </FormSection>
          </>
        )}
        {formError && (
          <Notice warning dismissible>
            {formError}
          </Notice>
        )}
      </FormDialog>

      <ConfirmDialog
        open={Boolean(confirm)}
        onOpenChange={(open) => {
          if (!open) setConfirm(null);
        }}
        title={confirm?.title ?? ''}
        consequence={confirm?.consequence ?? ''}
        confirmLabel={confirm?.confirmLabel ?? 'Confirm'}
        tone={confirm?.tone ?? 'bad'}
        onConfirm={() => confirm?.run()}
      />
    </>
  );
}
