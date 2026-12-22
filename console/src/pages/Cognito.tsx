import { useCallback, useEffect, useMemo, useState } from 'react';
import { toast } from 'sonner';
import { Input } from '@/components/ui/input';
import {
  ActionButton,
  ClickableRow,
  CodeBlock,
  ConfirmDialog,
  ConsoleSelect,
  CopyButton,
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
  StatusBadge,
  Tabs,
} from '@/components/console-ui';
import {
  adminConfirmSignUp,
  adminCreateUser,
  adminDisableUser,
  adminEnableUser,
  adminGetUser,
  adminInitiateAuthPassword,
  adminSetUserPassword,
  createGroup,
  createUserPool,
  createUserPoolClient,
  deleteGroup,
  deleteUserPool,
  deleteUserPoolClient,
  type AuthTokenResult,
  describeUserPool,
  initiateAuthPassword,
  jwksUrl,
  listGroups,
  listUserPoolClients,
  listUserPools,
  listUsers,
  type PoolClient,
  type PoolDetail,
  type PoolGroup,
  type PoolSummary,
  type PoolUserDetail,
  type PoolUserSummary,
} from '../services/cognito';

type TabId = 'Users' | 'Groups' | 'App clients' | 'Overview' | 'Auth debugger';
type DialogMode = '' | 'pool' | 'user' | 'password' | 'group' | 'client';

function authResultJson(result: AuthTokenResult | null): string {
  if (!result) return '';
  return JSON.stringify(result, null, 2);
}

function userStatusTone(status?: string, enabled?: boolean): 'ok' | 'warn' | 'bad' | 'neutral' {
  if (enabled === false) return 'bad';
  if (!status) return 'neutral';
  if (status === 'CONFIRMED') return 'ok';
  if (status.toUpperCase().includes('UNCONFIRMED')) return 'warn';
  return 'neutral';
}

function formatCreated(value?: string): string {
  if (!value) return '—';
  return value.slice(0, 10);
}

export default function CognitoPage() {
  const [pools, setPools] = useState<PoolSummary[]>([]);
  const [selectedId, setSelectedId] = useState('');
  const [tab, setTab] = useState<TabId>('Users');
  const [detail, setDetail] = useState<PoolDetail | null>(null);
  const [clients, setClients] = useState<PoolClient[]>([]);
  const [groups, setGroups] = useState<PoolGroup[]>([]);
  const [users, setUsers] = useState<PoolUserSummary[]>([]);
  const [usersToken, setUsersToken] = useState<string | undefined>();
  const [usersNextToken, setUsersNextToken] = useState<string | undefined>();
  const [selectedUsername, setSelectedUsername] = useState('');
  const [userDetail, setUserDetail] = useState<PoolUserDetail | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [formErr, setFormErr] = useState('');
  const [dlg, setDlg] = useState<DialogMode>('');
  const [confirm, setConfirm] = useState<null | { title: string; consequence: string; run: () => void }>(
    null,
  );
  const [newClientSecret, setNewClientSecret] = useState<string | null>(null);

  const [formPoolName, setFormPoolName] = useState('');
  const [formSignIn, setFormSignIn] = useState('Email');
  const [formMfa, setFormMfa] = useState('No MFA');
  const [formUsername, setFormUsername] = useState('');
  const [formEmail, setFormEmail] = useState('');
  const [formVerified, setFormVerified] = useState('Yes');
  const [formTempPassword, setFormTempPassword] = useState('');
  const [formPassword, setFormPassword] = useState('');
  const [formPermanent, setFormPermanent] = useState('Permanent');
  const [formGroupName, setFormGroupName] = useState('');
  const [formGroupDesc, setFormGroupDesc] = useState('');
  const [formGroupPrec, setFormGroupPrec] = useState('');
  const [formClientName, setFormClientName] = useState('');
  const [formClientSecret, setFormClientSecret] = useState("Don't generate a client secret");

  const [authClientId, setAuthClientId] = useState('');
  const [authUsername, setAuthUsername] = useState('');
  const [authPassword, setAuthPassword] = useState('');
  const [authUseAdmin, setAuthUseAdmin] = useState(false);
  const [authResult, setAuthResult] = useState<AuthTokenResult | null>(null);
  const [authBusy, setAuthBusy] = useState(false);

  const selectedPool = pools.find((p) => p.id === selectedId) ?? null;

  const userAttributesObj = useMemo(() => {
    if (!userDetail) return null;
    return Object.fromEntries(userDetail.attributes.map((a) => [a.name, a.value ?? '']));
  }, [userDetail]);

  const loadPools = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const listed = await listUserPools();
      setPools(listed);
      if (listed.length > 0 && !listed.some((p) => p.id === selectedId)) {
        setSelectedId(listed[0]!.id);
      }
      if (listed.length === 0) {
        setSelectedId('');
        setDetail(null);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list Cognito user pools');
      setPools([]);
    } finally {
      setLoading(false);
    }
  }, [selectedId]);

  const loadPoolResources = useCallback(async (poolId: string) => {
    const [d, c, g] = await Promise.all([
      describeUserPool(poolId),
      listUserPoolClients(poolId),
      listGroups(poolId),
    ]);
    setDetail(d);
    setClients(c);
    setGroups(g);
    if (c.length > 0 && !c.some((x) => x.clientId === authClientId)) {
      setAuthClientId(c[0]!.clientId);
    }
  }, [authClientId]);

  const loadUsers = useCallback(
    async (poolId: string, paginationToken?: string) => {
      setError(null);
      setLoading(true);
      try {
        const result = await listUsers(poolId, { paginationToken });
        setUsers(result.users);
        setUsersToken(paginationToken);
        setUsersNextToken(result.paginationToken);
        if (result.users.length > 0 && !result.users.some((u) => u.username === selectedUsername)) {
          setSelectedUsername(result.users[0]!.username);
        }
        if (result.users.length === 0) {
          setSelectedUsername('');
          setUserDetail(null);
        }
      } catch (err) {
        setUsers([]);
        setUsersNextToken(undefined);
        setUserDetail(null);
        setError(err instanceof Error ? err.message : 'Failed to list users');
      } finally {
        setLoading(false);
      }
    },
    [selectedUsername],
  );

  const refreshSelectedUser = useCallback(async () => {
    if (!selectedId || !selectedUsername) return;
    const u = await adminGetUser(selectedId, selectedUsername);
    setUserDetail(u);
    await loadUsers(selectedId, usersToken);
  }, [selectedId, selectedUsername, usersToken, loadUsers]);

  useEffect(() => {
    void loadPools();
  }, [loadPools]);

  useEffect(() => {
    if (!selectedId) {
      setDetail(null);
      setClients([]);
      setGroups([]);
      setUsers([]);
      setUserDetail(null);
      return;
    }
    void (async () => {
      setLoading(true);
      setError(null);
      try {
        await loadPoolResources(selectedId);
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Failed to load user pool');
      } finally {
        setLoading(false);
      }
    })();
  }, [selectedId, loadPoolResources]);

  useEffect(() => {
    if (!selectedId || tab !== 'Users') return;
    void loadUsers(selectedId);
  }, [selectedId, tab, loadUsers]);

  useEffect(() => {
    if (!selectedId || !selectedUsername || tab !== 'Users') {
      setUserDetail(null);
      return;
    }
    void (async () => {
      setLoading(true);
      try {
        setUserDetail(await adminGetUser(selectedId, selectedUsername));
      } catch (err) {
        setUserDetail(null);
        setError(err instanceof Error ? err.message : 'Failed to load user');
      } finally {
        setLoading(false);
      }
    })();
  }, [selectedId, selectedUsername, tab]);

  async function runUserAction(action: () => Promise<void>, successText: string) {
    setLoading(true);
    setError(null);
    try {
      await action();
      toast.success(successText);
      await refreshSelectedUser();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Action failed');
    } finally {
      setLoading(false);
    }
  }

  async function handleDialogSubmit(): Promise<boolean> {
    setFormErr('');
    if (dlg === 'pool') {
      if (!/^[\w+=,.@-]{1,128}$/.test(formPoolName.trim())) {
        setFormErr('Pool name: 1–128 characters.');
        return false;
      }
      setLoading(true);
      try {
        const id = await createUserPool(formPoolName, { signIn: formSignIn, mfa: formMfa });
        toast.success(`User pool ${formPoolName.trim()} created`);
        setSelectedId(id);
        await loadPools();
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'CreateUserPool failed');
        return false;
      } finally {
        setLoading(false);
      }
    }

    if (dlg === 'user' && selectedId) {
      if (!/^[\w.@+-]{1,128}$/.test(formUsername.trim())) {
        setFormErr('Enter a valid username.');
        return false;
      }
      if (users.some((u) => u.username === formUsername.trim())) {
        setFormErr('User already exists in this pool.');
        return false;
      }
      if (formEmail && !/^\S+@\S+\.\S+$/.test(formEmail)) {
        setFormErr('Enter a valid email address.');
        return false;
      }
      if (formTempPassword && formTempPassword.length < 8) {
        setFormErr('Temporary password must have at least 8 characters.');
        return false;
      }
      setLoading(true);
      try {
        const username = await adminCreateUser(selectedId, {
          username: formUsername.trim(),
          email: formEmail.trim() || undefined,
          temporaryPassword: formTempPassword || 'TempPass1!',
          emailVerified: formVerified === 'Yes',
        });
        toast.success(`User ${username} created`);
        setSelectedUsername(username);
        await loadUsers(selectedId);
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'Failed to create user');
        return false;
      } finally {
        setLoading(false);
      }
    }

    if (dlg === 'password' && selectedId && userDetail) {
      const pw = formPassword;
      if (pw.length < 8 || !/[A-Z]/.test(pw) || !/[a-z]/.test(pw) || !/\d/.test(pw)) {
        setFormErr('Password needs 8+ characters with upper case, lower case, and a number.');
        return false;
      }
      setLoading(true);
      try {
        await adminSetUserPassword(
          selectedId,
          userDetail.username,
          pw,
          formPermanent.startsWith('Permanent'),
        );
        toast.success(
          formPermanent.startsWith('Permanent') ? 'Permanent password set' : 'Temporary password set',
        );
        await refreshSelectedUser();
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'Failed to set password');
        return false;
      } finally {
        setLoading(false);
      }
    }

    if (dlg === 'group' && selectedId) {
      if (!/^[\w+=,.@-]{1,128}$/.test(formGroupName.trim())) {
        setFormErr('Enter a unique group name.');
        return false;
      }
      if (groups.some((g) => g.groupName === formGroupName.trim())) {
        setFormErr('Group already exists.');
        return false;
      }
      setLoading(true);
      try {
        await createGroup(
          selectedId,
          formGroupName.trim(),
          formGroupDesc,
          formGroupPrec ? Number(formGroupPrec) : undefined,
        );
        toast.success('Group created');
        await loadPoolResources(selectedId);
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'CreateGroup failed');
        return false;
      } finally {
        setLoading(false);
      }
    }

    if (dlg === 'client' && selectedId) {
      if (!formClientName.trim()) {
        setFormErr('App client name is required.');
        return false;
      }
      setLoading(true);
      try {
        const created = await createUserPoolClient(
          selectedId,
          formClientName.trim(),
          formClientSecret === 'Generate a client secret',
        );
        if (created.clientSecret) setNewClientSecret(created.clientSecret);
        toast.success('App client created');
        await loadPoolResources(selectedId);
        return true;
      } catch (err) {
        setFormErr(err instanceof Error ? err.message : 'CreateUserPoolClient failed');
        return false;
      } finally {
        setLoading(false);
      }
    }

    return false;
  }

  async function handleAuthTest() {
    if (!selectedId || !authClientId || !authUsername.trim() || !authPassword) return;
    setAuthBusy(true);
    setError(null);
    try {
      const result = authUseAdmin
        ? await adminInitiateAuthPassword({
            userPoolId: selectedId,
            clientId: authClientId,
            username: authUsername.trim(),
            password: authPassword,
          })
        : await initiateAuthPassword({
            clientId: authClientId,
            username: authUsername.trim(),
            password: authPassword,
          });
      setAuthResult(result);
      toast.success(authUseAdmin ? 'AdminInitiateAuth succeeded' : 'InitiateAuth succeeded');
    } catch (err) {
      setAuthResult(null);
      setError(err instanceof Error ? err.message : 'Auth failed');
    } finally {
      setAuthBusy(false);
    }
  }

  const isUnconfirmed =
    userDetail?.status != null && userDetail.status.toUpperCase().includes('UNCONFIRMED');

  const jwks = selectedId ? jwksUrl(selectedId) : '';

  const dialogTitle =
    dlg === 'pool'
      ? 'Create user pool'
      : dlg === 'user'
        ? 'Create user'
        : dlg === 'password'
          ? `Reset password for ${userDetail?.username ?? ''}`
          : dlg === 'group'
            ? 'Create group'
            : dlg === 'client'
              ? 'Create app client'
              : '';

  const dialogSubmit = dlg === 'password' ? 'Save' : 'Create';

  return (
    <>
      <PageHeader
        title="Cognito"
        description="Create user pools and manage users, groups, and app clients."
        actions={
          <div className="inline-actions">
            <ActionButton
              action="create"
              disabled={loading}
              onClick={() => {
                setFormPoolName('');
                setFormSignIn('Email');
                setFormMfa('No MFA');
                setFormErr('');
                setDlg('pool');
              }}
            >
              Create user pool
            </ActionButton>
            <ActionButton
              action="refresh"
              disabled={loading}
              onClick={() => {
                void loadPools();
                if (selectedId) {
                  void loadPoolResources(selectedId);
                  if (tab === 'Users') void loadUsers(selectedId, usersToken);
                }
              }}
            >
              Refresh
            </ActionButton>
          </div>
        }
      />

      <Notice warning>
        Public signup verification codes are captured in{' '}
        <a href="/ses">SES → Outbox</a>. Pools can also be seeded from the Dashboard or Terraform (
        <code>examples/terraform/cognito</code>).
      </Notice>

      {error && (
        <Notice warning dismissible>
          {error}
        </Notice>
      )}

      <Panel title="User pools" actions={<span className="count">{pools.length}</span>}>
        {pools.length ? (
          <div className="table-scroll">
            <DataTable>
              <DataTableHead>
                <tr>
                  <th>Name</th>
                  <th>User pool ID</th>
                  <th>Created</th>
                  <th aria-label="Actions" />
                </tr>
              </DataTableHead>
              <DataTableBody>
                {pools.map((p) => (
                  <ClickableRow
                    key={p.id}
                    selected={p.id === selectedId}
                    onSelect={() => {
                      setSelectedId(p.id);
                      setSelectedUsername('');
                    }}
                  >
                    <td>
                      <code>{p.name || p.id}</code>
                    </td>
                    <td>
                      <code>{p.id}</code>
                    </td>
                    <td>{formatCreated(p.created)}</td>
                    <td onClick={(e) => e.stopPropagation()}>
                      <ActionButton
                        action="delete"
                        iconOnly
                        title="Delete pool"
                        aria-label="Delete pool"
                        disabled={loading}
                        onClick={() =>
                          setConfirm({
                            title: `Delete user pool ${p.name || p.id}?`,
                            consequence: 'The pool, its users, groups, and app clients are removed.',
                            run: () => {
                              void (async () => {
                                setLoading(true);
                                try {
                                  await deleteUserPool(p.id);
                                  toast.success('User pool deleted');
                                  if (selectedId === p.id) setSelectedId('');
                                  await loadPools();
                                } catch (err) {
                                  setError(err instanceof Error ? err.message : 'DeleteUserPool failed');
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
                ))}
              </DataTableBody>
            </DataTable>
          </div>
        ) : (
          <EmptyState resource="user pools" action="Use Create user pool to add one." />
        )}
      </Panel>

      {selectedPool && (
        <Panel title={detail?.name || selectedPool.name}>
          <Tabs
            tabs={['Users', 'Groups', 'App clients', 'Overview', 'Auth debugger']}
            active={tab}
            onChange={(t) => setTab(t as TabId)}
          />

          {tab === 'Overview' && (
            <div className="detail-grid">
              <CopyField label="User pool ID" value={detail?.id ?? selectedId} />
              {detail?.arn ? <CopyField label="ARN" value={detail.arn} /> : null}
              <DetailField label="Status">
                <StatusBadge tone="ok">{detail?.status ?? 'Enabled'}</StatusBadge>
              </DetailField>
              <DetailField label="Created">
                <code>{detail?.created ?? '—'}</code>
              </DetailField>
              <DetailField label="Token signing key URL">
                <a href={jwks} target="_blank" rel="noreferrer" className="break-all">
                  {jwks}
                </a>
              </DetailField>
            </div>
          )}

          {tab === 'Users' && (
            <>
              <div className="inline-actions">
                <ActionButton
                  action="create"
                  disabled={loading}
                  onClick={() => {
                    setFormUsername('');
                    setFormEmail('');
                    setFormVerified('Yes');
                    setFormTempPassword('');
                    setFormErr('');
                    setDlg('user');
                  }}
                >
                  Create user
                </ActionButton>
              </div>
              <div className="split-view cognito-users-split">
                <div className="cognito-users-list">
                  {users.length ? (
                    <div className="table-scroll">
                      <DataTable>
                        <DataTableHead>
                          <tr>
                            <th>Username</th>
                            <th>Email</th>
                            <th>Status</th>
                          </tr>
                        </DataTableHead>
                        <DataTableBody>
                          {users.map((u) => (
                            <ClickableRow
                              key={u.username}
                              selected={u.username === selectedUsername}
                              onSelect={() => {
                                setSelectedUsername(u.username);
                              }}
                            >
                              <td className="max-w-[14rem] truncate font-mono text-xs" title={u.username}>
                                <code>{u.username}</code>
                              </td>
                              <td className="max-w-[18rem] truncate text-xs" title={u.email ?? undefined}>
                                {u.email ?? '—'}
                              </td>
                              <td>
                                <StatusBadge tone={userStatusTone(u.status, u.enabled)}>
                                  {u.enabled === false ? 'Disabled' : u.status ?? '—'}
                                </StatusBadge>
                              </td>
                            </ClickableRow>
                          ))}
                        </DataTableBody>
                      </DataTable>
                    </div>
                  ) : (
                    <EmptyState resource="users" action="Use Create user to add one." />
                  )}
                  {usersNextToken && (
                    <div className="inline-actions pt-2">
                      <ActionButton
                        action="load"
                        disabled={loading}
                        onClick={() => void loadUsers(selectedId, usersNextToken)}
                      >
                        Next page
                      </ActionButton>
                    </div>
                  )}
                </div>
                <div>
                  {userDetail ? (
                    <div className="form-stack">
                      <h3>
                        <code>{userDetail.username}</code>
                      </h3>
                      {userAttributesObj && <CodeBlock value={userAttributesObj} />}
                      <DetailField label="Groups">
                        <code>None</code>
                      </DetailField>
                      <div className="inline-actions flex-wrap">
                        <ActionButton
                          action="edit"
                          disabled
                          title="AdminUpdateUserAttributes is not supported in the Simulith runtime"
                        >
                          Edit attributes
                        </ActionButton>
                        <ActionButton
                          action="password"
                          disabled={loading}
                          onClick={() => {
                            setFormPassword('');
                            setFormPermanent('Permanent');
                            setFormErr('');
                            setDlg('password');
                          }}
                        >
                          Reset password
                        </ActionButton>
                        {isUnconfirmed && (
                          <ActionButton
                            action="confirm"
                            disabled={loading}
                            onClick={() =>
                              void runUserAction(
                                () => adminConfirmSignUp(selectedId, userDetail.username),
                                'User confirmed',
                              )
                            }
                          >
                            Confirm
                          </ActionButton>
                        )}
                        <ActionButton
                          action="create"
                          disabled
                          title={
                            groups.length === 0
                              ? 'Create a group in the Groups tab first'
                              : 'AdminAddUserToGroup is not supported in the Simulith runtime'
                          }
                        >
                          Add to group
                        </ActionButton>
                        <ActionButton
                          action="toggle"
                          disabled={loading}
                          onClick={() =>
                            void runUserAction(
                              () =>
                                userDetail.enabled === false
                                  ? adminEnableUser(selectedId, userDetail.username)
                                  : adminDisableUser(selectedId, userDetail.username),
                              userDetail.enabled === false ? 'User enabled' : 'User disabled',
                            )
                          }
                        >
                          {userDetail.enabled === false ? 'Enable' : 'Disable'}
                        </ActionButton>
                        <ActionButton
                          action="delete"
                          disabled
                          title={
                            userDetail.enabled !== false
                              ? 'Disable the user before deleting'
                              : 'AdminDeleteUser is not supported in the Simulith runtime'
                          }
                        >
                          Delete
                        </ActionButton>
                      </div>
                      {userDetail.enabled !== false && (
                        <p className="muted text-xs">Disable the user to delete it, as in AWS.</p>
                      )}
                    </div>
                  ) : (
                    <EmptyState resource="user selection" action="Select a user." />
                  )}
                </div>
              </div>
            </>
          )}

          {tab === 'Groups' && (
            <>
              <div className="inline-actions">
                <ActionButton
                  action="create"
                  disabled={loading}
                  onClick={() => {
                    setFormGroupName('');
                    setFormGroupDesc('');
                    setFormGroupPrec('');
                    setFormErr('');
                    setDlg('group');
                  }}
                >
                  Create group
                </ActionButton>
              </div>
              {groups.length ? (
                <div className="table-scroll">
                  <DataTable>
                    <DataTableHead>
                      <tr>
                        <th>Group name</th>
                        <th>Description</th>
                        <th>Precedence</th>
                        <th aria-label="Actions" />
                      </tr>
                    </DataTableHead>
                    <DataTableBody>
                      {groups.map((g) => (
                        <tr key={g.groupName}>
                          <td>
                            <code>{g.groupName}</code>
                          </td>
                          <td>{g.description || '—'}</td>
                          <td>{g.precedence ?? '—'}</td>
                          <td>
                            <ActionButton
                              action="delete"
                              iconOnly
                              title="Delete group"
                              aria-label="Delete group"
                              disabled={loading}
                              onClick={() =>
                                setConfirm({
                                  title: `Delete group ${g.groupName}?`,
                                  consequence: 'The group is removed from the pool.',
                                  run: () => {
                                    void (async () => {
                                      setLoading(true);
                                      try {
                                        await deleteGroup(selectedId, g.groupName);
                                        toast.success('Group deleted');
                                        await loadPoolResources(selectedId);
                                      } catch (err) {
                                        setError(err instanceof Error ? err.message : 'DeleteGroup failed');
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
                <EmptyState resource="groups" action="Use Create group to add one." />
              )}
            </>
          )}

          {tab === 'App clients' && (
            <>
              <div className="inline-actions">
                <ActionButton
                  action="create"
                  disabled={loading}
                  onClick={() => {
                    setFormClientName('');
                    setFormClientSecret("Don't generate a client secret");
                    setFormErr('');
                    setDlg('client');
                  }}
                >
                  Create app client
                </ActionButton>
              </div>
              {newClientSecret && (
                <Notice warning>
                  Copy the client secret now; it is shown only once.{' '}
                  <CopyButton value={newClientSecret} label="Copy secret" />
                </Notice>
              )}
              {clients.length ? (
                <div className="table-scroll">
                  <DataTable>
                    <DataTableHead>
                      <tr>
                        <th>App client name</th>
                        <th>Client ID</th>
                        <th aria-label="Actions" />
                      </tr>
                    </DataTableHead>
                    <DataTableBody>
                      {clients.map((c) => (
                        <tr key={c.clientId}>
                          <td>
                            <code>{c.clientName ?? '—'}</code>
                          </td>
                          <td>
                            <div className="copy-value">
                              <code>{c.clientId}</code>
                              <CopyButton value={c.clientId} />
                            </div>
                          </td>
                          <td>
                            <ActionButton
                              action="delete"
                              iconOnly
                              title="Delete client"
                              aria-label="Delete client"
                              disabled={loading}
                              onClick={() =>
                                setConfirm({
                                  title: `Delete app client ${c.clientName ?? c.clientId}?`,
                                  consequence: 'Applications using this client ID can no longer sign in.',
                                  run: () => {
                                    void (async () => {
                                      setLoading(true);
                                      try {
                                        await deleteUserPoolClient(selectedId, c.clientId);
                                        toast.success('App client deleted');
                                        await loadPoolResources(selectedId);
                                      } catch (err) {
                                        setError(
                                          err instanceof Error ? err.message : 'DeleteUserPoolClient failed',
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
                          </td>
                        </tr>
                      ))}
                    </DataTableBody>
                  </DataTable>
                </div>
              ) : (
                <EmptyState resource="app clients" action="Use Create app client to add one." />
              )}
            </>
          )}

          {tab === 'Auth debugger' && (
            <div className="detail-grid">
              <Notice>
                Developer tool — AWS Console uses Hosted UI. Requires{' '}
                <code>ALLOW_USER_PASSWORD_AUTH</code> on the app client.
              </Notice>
              <Panel title="Sign-in test" className="action-panel">
                <FormSection title="Credentials">
                  <Field label="App client">
                    <ConsoleSelect
                      value={authClientId}
                      onChange={(e) => setAuthClientId(e.target.value)}
                    >
                      {clients.map((c) => (
                        <option key={c.clientId} value={c.clientId}>
                          {c.clientName ?? c.clientId}
                        </option>
                      ))}
                    </ConsoleSelect>
                  </Field>
                  <Field label="Username">
                    <Input
                      className="font-mono text-sm"
                      value={authUsername}
                      onChange={(e) => setAuthUsername(e.target.value)}
                      placeholder={selectedUsername || 'demo-user'}
                    />
                  </Field>
                  <Field label="Password">
                    <Input
                      type="password"
                      className="font-mono text-sm"
                      value={authPassword}
                      onChange={(e) => setAuthPassword(e.target.value)}
                      placeholder="Password"
                      autoComplete="off"
                    />
                  </Field>
                  <label className="inline-flex items-center gap-2 text-sm">
                    <input
                      type="checkbox"
                      checked={authUseAdmin}
                      onChange={(e) => setAuthUseAdmin(e.target.checked)}
                    />
                    Use AdminInitiateAuth (ADMIN_USER_PASSWORD_AUTH)
                  </label>
                </FormSection>
                <div className="inline-actions">
                  <ActionButton
                    action="cancel"
                    disabled={authBusy}
                    onClick={() => {
                      setAuthResult(null);
                      setAuthPassword('');
                    }}
                  >
                    Clear
                  </ActionButton>
                  <ActionButton
                    action="run"
                    disabled={
                      authBusy ||
                      !authClientId ||
                      !authUsername.trim() ||
                      !authPassword ||
                      clients.length === 0
                    }
                    onClick={() => void handleAuthTest()}
                  >
                    {authUseAdmin ? 'AdminInitiateAuth' : 'InitiateAuth'}
                  </ActionButton>
                </div>
                {authResult && (
                  <>
                    <DetailField label="Result">
                      {authResult.challengeName ? (
                        <StatusBadge tone="warn">{authResult.challengeName}</StatusBadge>
                      ) : (
                        <StatusBadge tone="ok">AuthenticationResult</StatusBadge>
                      )}
                    </DetailField>
                    <CodeBlock value={authResultJson(authResult)} />
                  </>
                )}
              </Panel>
            </div>
          )}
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
        {dlg === 'pool' && (
          <FormSection title="User pool">
            <Field fullWidth label="User pool name">
              <Input value={formPoolName} onChange={(e) => setFormPoolName(e.target.value)} />
            </Field>
            <Field label="Sign-in identifiers">
              <ConsoleSelect value={formSignIn} onChange={(e) => setFormSignIn(e.target.value)}>
                {['Email', 'Username', 'Username, Email', 'Phone number'].map((o) => (
                  <option key={o} value={o}>
                    {o}
                  </option>
                ))}
              </ConsoleSelect>
            </Field>
            <Field label="Multi-factor authentication">
              <ConsoleSelect value={formMfa} onChange={(e) => setFormMfa(e.target.value)}>
                {['No MFA', 'Optional MFA', 'Require MFA'].map((o) => (
                  <option key={o} value={o}>
                    {o}
                  </option>
                ))}
              </ConsoleSelect>
            </Field>
          </FormSection>
        )}

        {dlg === 'user' && (
          <FormSection title="User">
            <Field fullWidth label="Username">
              <Input value={formUsername} onChange={(e) => setFormUsername(e.target.value)} />
            </Field>
            <Field label="Email address">
              <Input value={formEmail} onChange={(e) => setFormEmail(e.target.value)} />
            </Field>
            <Field label="Mark email as verified">
              <ConsoleSelect value={formVerified} onChange={(e) => setFormVerified(e.target.value)}>
                <option value="Yes">Yes</option>
                <option value="No">No</option>
              </ConsoleSelect>
            </Field>
            <Field label="Temporary password" hint="Leave blank to generate one">
              <Input
                type="password"
                value={formTempPassword}
                onChange={(e) => setFormTempPassword(e.target.value)}
              />
            </Field>
          </FormSection>
        )}

        {dlg === 'password' && (
          <FormSection title="Password">
            <Field label="New password">
              <Input
                type="password"
                value={formPassword}
                onChange={(e) => setFormPassword(e.target.value)}
              />
            </Field>
            <Field label="Password type">
              <ConsoleSelect value={formPermanent} onChange={(e) => setFormPermanent(e.target.value)}>
                <option value="Permanent">Permanent</option>
                <option value="Temporary (must change at next sign-in)">
                  Temporary (must change at next sign-in)
                </option>
              </ConsoleSelect>
            </Field>
          </FormSection>
        )}

        {dlg === 'group' && (
          <FormSection title="Group">
            <Field fullWidth label="Group name">
              <Input value={formGroupName} onChange={(e) => setFormGroupName(e.target.value)} />
            </Field>
            <Field fullWidth label="Description">
              <Input value={formGroupDesc} onChange={(e) => setFormGroupDesc(e.target.value)} />
            </Field>
            <Field label="Precedence (optional)">
              <Input
                type="number"
                value={formGroupPrec}
                onChange={(e) => setFormGroupPrec(e.target.value)}
              />
            </Field>
          </FormSection>
        )}

        {dlg === 'client' && (
          <FormSection title="App client">
            <Field fullWidth label="App client name">
              <Input value={formClientName} onChange={(e) => setFormClientName(e.target.value)} />
            </Field>
            <Field label="Client secret">
              <ConsoleSelect value={formClientSecret} onChange={(e) => setFormClientSecret(e.target.value)}>
                <option value="Don't generate a client secret">Don&apos;t generate a client secret</option>
                <option value="Generate a client secret">Generate a client secret</option>
              </ConsoleSelect>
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
