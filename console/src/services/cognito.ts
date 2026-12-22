import {
  AdminConfirmSignUpCommand,
  AdminCreateUserCommand,
  AdminDisableUserCommand,
  AdminEnableUserCommand,
  AdminGetUserCommand,
  AdminInitiateAuthCommand,
  AdminSetUserPasswordCommand,
  CognitoIdentityProviderClient,
  CreateGroupCommand,
  CreateUserPoolClientCommand,
  CreateUserPoolCommand,
  DeleteGroupCommand,
  DeleteUserPoolClientCommand,
  DeleteUserPoolCommand,
  InitiateAuthCommand,
  DescribeUserPoolCommand,
  ListGroupsCommand,
  ListUserPoolClientsCommand,
  ListUsersCommand,
  ListUserPoolsCommand,
  type UsernameAttributeType,
  type UserPoolMfaType,
} from '@aws-sdk/client-cognito-identity-provider';
import { awsCredentials, awsRegion, runtimeEndpoint } from '../config';

const client = new CognitoIdentityProviderClient({
  region: awsRegion,
  endpoint: runtimeEndpoint(),
  credentials: awsCredentials,
});

export type PoolSummary = {
  id: string;
  name: string;
  created?: string;
};

export type PoolDetail = PoolSummary & {
  arn?: string;
  status?: string;
};

export type PoolClient = {
  clientId: string;
  clientName?: string;
};

export type PoolGroup = {
  groupName: string;
  description?: string;
  precedence?: number;
};

export type PoolUserAttribute = {
  name: string;
  value?: string;
};

export type PoolUserSummary = {
  username: string;
  email?: string;
  status?: string;
  enabled?: boolean;
  created?: string;
};

export type PoolUserDetail = PoolUserSummary & {
  modified?: string;
  attributes: PoolUserAttribute[];
};

export type ListUsersResult = {
  users: PoolUserSummary[];
  paginationToken?: string;
};

export function jwksUrl(userPoolId: string): string {
  return `${runtimeEndpoint()}/${userPoolId}/.well-known/jwks.json`;
}

function formatDate(value: Date | string | undefined): string | undefined {
  if (!value) return undefined;
  if (value instanceof Date) return value.toISOString();
  return String(value);
}

export async function listUserPools(): Promise<PoolSummary[]> {
  const out = await client.send(new ListUserPoolsCommand({ MaxResults: 60 }));
  return (out.UserPools ?? [])
    .map((p) => ({
      id: p.Id ?? '',
      name: p.Name ?? '',
      created: formatDate(p.CreationDate as Date | undefined),
    }))
    .filter((p) => p.id !== '')
    .sort((a, b) => a.name.localeCompare(b.name) || a.id.localeCompare(b.id));
}

export async function describeUserPool(userPoolId: string): Promise<PoolDetail> {
  const out = await client.send(new DescribeUserPoolCommand({ UserPoolId: userPoolId }));
  const p = out.UserPool;
  if (!p?.Id) {
    throw new Error('User pool not found');
  }
  return {
    id: p.Id,
    name: p.Name ?? '',
    arn: p.Arn,
    status: p.Status,
    created: formatDate(p.CreationDate as Date | undefined),
  };
}

export async function listUserPoolClients(userPoolId: string): Promise<PoolClient[]> {
  const out = await client.send(
    new ListUserPoolClientsCommand({ UserPoolId: userPoolId, MaxResults: 60 }),
  );
  return (out.UserPoolClients ?? [])
    .map((c) => ({
      clientId: c.ClientId ?? '',
      clientName: c.ClientName,
    }))
    .filter((c) => c.clientId !== '');
}

export async function listGroups(userPoolId: string): Promise<PoolGroup[]> {
  const out = await client.send(new ListGroupsCommand({ UserPoolId: userPoolId, Limit: 60 }));
  return (out.Groups ?? [])
    .map((g) => ({
      groupName: g.GroupName ?? '',
      description: g.Description,
      precedence: g.Precedence,
    }))
    .filter((g) => g.groupName !== '');
}

function attributeValue(
  attrs: { Name?: string; Value?: string }[] | undefined,
  name: string,
): string | undefined {
  return attrs?.find((a) => a.Name === name)?.Value;
}

function mapUserAttributes(
  attrs: { Name?: string; Value?: string }[] | undefined,
): PoolUserAttribute[] {
  return (attrs ?? [])
    .map((a) => ({
      name: a.Name ?? '',
      value: a.Value,
    }))
    .filter((a) => a.name !== '');
}

export async function listUsers(
  userPoolId: string,
  options?: { limit?: number; paginationToken?: string },
): Promise<ListUsersResult> {
  const out = await client.send(
    new ListUsersCommand({
      UserPoolId: userPoolId,
      Limit: options?.limit ?? 60,
      PaginationToken: options?.paginationToken,
    }),
  );
  const users = (out.Users ?? [])
    .map((u) => ({
      username: u.Username ?? '',
      email: attributeValue(u.Attributes, 'email'),
      status: u.UserStatus,
      enabled: u.Enabled,
      created: formatDate(u.UserCreateDate as Date | undefined),
    }))
    .filter((u) => u.username !== '');
  return {
    users,
    paginationToken: out.PaginationToken,
  };
}

export async function adminCreateUser(
  userPoolId: string,
  input: { username: string; email?: string; temporaryPassword: string; emailVerified?: boolean },
): Promise<string> {
  const attributes = input.email
    ? [
        { Name: 'email', Value: input.email },
        { Name: 'email_verified', Value: input.emailVerified === false ? 'false' : 'true' },
      ]
    : undefined;
  const out = await client.send(
    new AdminCreateUserCommand({
      UserPoolId: userPoolId,
      Username: input.username,
      TemporaryPassword: input.temporaryPassword,
      MessageAction: 'SUPPRESS',
      UserAttributes: attributes,
    }),
  );
  const username = out.User?.Username;
  if (!username) {
    throw new Error('User creation returned no username');
  }
  return username;
}

export async function adminSetUserPassword(
  userPoolId: string,
  username: string,
  password: string,
  permanent = true,
): Promise<void> {
  await client.send(
    new AdminSetUserPasswordCommand({
      UserPoolId: userPoolId,
      Username: username,
      Password: password,
      Permanent: permanent,
    }),
  );
}

export async function adminConfirmSignUp(userPoolId: string, username: string): Promise<void> {
  await client.send(
    new AdminConfirmSignUpCommand({
      UserPoolId: userPoolId,
      Username: username,
    }),
  );
}

export async function adminEnableUser(userPoolId: string, username: string): Promise<void> {
  await client.send(
    new AdminEnableUserCommand({
      UserPoolId: userPoolId,
      Username: username,
    }),
  );
}

export async function adminDisableUser(userPoolId: string, username: string): Promise<void> {
  await client.send(
    new AdminDisableUserCommand({
      UserPoolId: userPoolId,
      Username: username,
    }),
  );
}

export type AuthTokenResult = {
  accessToken?: string;
  idToken?: string;
  refreshToken?: string;
  expiresIn?: number;
  tokenType?: string;
  challengeName?: string;
  session?: string;
  challengeParameters?: Record<string, string>;
};

function mapAuthenticationResult(
  out: {
    AuthenticationResult?: {
      AccessToken?: string;
      IdToken?: string;
      RefreshToken?: string;
      ExpiresIn?: number;
      TokenType?: string;
    };
    ChallengeName?: string;
    Session?: string;
    ChallengeParameters?: Record<string, string>;
  },
): AuthTokenResult {
  const ar = out.AuthenticationResult;
  return {
    accessToken: ar?.AccessToken,
    idToken: ar?.IdToken,
    refreshToken: ar?.RefreshToken,
    expiresIn: ar?.ExpiresIn,
    tokenType: ar?.TokenType,
    challengeName: out.ChallengeName,
    session: out.Session,
    challengeParameters: out.ChallengeParameters,
  };
}

export async function initiateAuthPassword(input: {
  clientId: string;
  username: string;
  password: string;
}): Promise<AuthTokenResult> {
  const clientId = input.clientId.trim();
  const username = input.username.trim();
  if (!clientId) throw new Error('Client ID is required');
  if (!username) throw new Error('Username is required');
  if (!input.password) throw new Error('Password is required');

  const out = await client.send(
    new InitiateAuthCommand({
      ClientId: clientId,
      AuthFlow: 'USER_PASSWORD_AUTH',
      AuthParameters: {
        USERNAME: username,
        PASSWORD: input.password,
      },
    }),
  );
  return mapAuthenticationResult(out);
}

export async function adminInitiateAuthPassword(input: {
  userPoolId: string;
  clientId: string;
  username: string;
  password: string;
}): Promise<AuthTokenResult> {
  const userPoolId = input.userPoolId.trim();
  const clientId = input.clientId.trim();
  const username = input.username.trim();
  if (!userPoolId || !clientId || !username) {
    throw new Error('User pool ID, client ID, and username are required');
  }
  if (!input.password) throw new Error('Password is required');

  const out = await client.send(
    new AdminInitiateAuthCommand({
      UserPoolId: userPoolId,
      ClientId: clientId,
      AuthFlow: 'ADMIN_USER_PASSWORD_AUTH',
      AuthParameters: {
        USERNAME: username,
        PASSWORD: input.password,
      },
    }),
  );
  return mapAuthenticationResult(out);
}

export async function createUserPool(
  poolName: string,
  options?: { signIn?: string; mfa?: string },
): Promise<string> {
  const aliases: Record<string, UsernameAttributeType[]> = {
    Email: ['email'],
    Username: [],
    'Username, Email': ['email'],
    'Phone number': ['phone_number'],
  };
  const mfaMap: Record<string, UserPoolMfaType> = {
    'No MFA': 'OFF',
    'Optional MFA': 'OPTIONAL',
    'Require MFA': 'ON',
  };
  const selectedAliases = aliases[options?.signIn ?? 'Email'] ?? ['email'];
  const out = await client.send(
    new CreateUserPoolCommand({
      PoolName: poolName.trim(),
      UsernameAttributes: selectedAliases.length ? selectedAliases : undefined,
      MfaConfiguration: mfaMap[options?.mfa ?? 'No MFA'] ?? 'OFF',
    }),
  );
  const id = out.UserPool?.Id;
  if (!id) throw new Error('CreateUserPool returned no pool ID');
  return id;
}

export async function deleteUserPool(userPoolId: string): Promise<void> {
  await client.send(new DeleteUserPoolCommand({ UserPoolId: userPoolId }));
}

export async function createUserPoolClient(
  userPoolId: string,
  clientName: string,
  generateSecret: boolean,
): Promise<PoolClient & { clientSecret?: string }> {
  const out = await client.send(
    new CreateUserPoolClientCommand({
      UserPoolId: userPoolId,
      ClientName: clientName.trim(),
      GenerateSecret: generateSecret,
    }),
  );
  const clientId = out.UserPoolClient?.ClientId;
  if (!clientId) throw new Error('CreateUserPoolClient returned no client ID');
  return {
    clientId,
    clientName: out.UserPoolClient?.ClientName,
    clientSecret: out.UserPoolClient?.ClientSecret,
  };
}

export async function deleteUserPoolClient(userPoolId: string, clientId: string): Promise<void> {
  await client.send(
    new DeleteUserPoolClientCommand({ UserPoolId: userPoolId, ClientId: clientId }),
  );
}

export async function createGroup(
  userPoolId: string,
  groupName: string,
  description?: string,
  precedence?: number,
): Promise<void> {
  await client.send(
    new CreateGroupCommand({
      UserPoolId: userPoolId,
      GroupName: groupName.trim(),
      Description: description?.trim() || undefined,
      Precedence: precedence,
    }),
  );
}

export async function deleteGroup(userPoolId: string, groupName: string): Promise<void> {
  await client.send(new DeleteGroupCommand({ UserPoolId: userPoolId, GroupName: groupName }));
}

export async function adminGetUser(
  userPoolId: string,
  username: string,
): Promise<PoolUserDetail> {
  const out = await client.send(
    new AdminGetUserCommand({ UserPoolId: userPoolId, Username: username }),
  );
  if (!out.Username) {
    throw new Error('User not found');
  }
  const attributes = mapUserAttributes(out.UserAttributes);
  return {
    username: out.Username,
    email: attributeValue(out.UserAttributes, 'email'),
    status: out.UserStatus,
    enabled: out.Enabled,
    created: formatDate(out.UserCreateDate as Date | undefined),
    modified: formatDate(out.UserLastModifiedDate as Date | undefined),
    attributes,
  };
}
