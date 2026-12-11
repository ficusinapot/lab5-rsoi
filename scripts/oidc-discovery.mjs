import assert from 'node:assert/strict';

export const localIssuer = 'http://127.0.0.1:8081/realms/lab5';

export async function discoverOIDC(issuer) {
  const base = new URL(issuer);
  const local = base.protocol === 'http:' && ['localhost', '127.0.0.1', '[::1]'].includes(base.hostname);
  assert.ok((base.protocol === 'https:' || local) &&
    !base.username && !base.password && !base.search && !base.hash, 'Use an HTTPS issuer or local HTTP');

  async function getJSON(url) {
    const response = await fetch(url, { redirect: 'error', signal: AbortSignal.timeout(10_000) });
    assert.ok(response.ok, 'OIDC metadata or JWKS request failed');
    return response.json();
  }

  const metadata = await getJSON(base.href.replace(/\/$/, '') + '/.well-known/openid-configuration');
  assert.equal(metadata.issuer, base.href, 'Unexpected issuer in OIDC discovery');

  function endpoint(uri) {
    const url = new URL(uri);
    assert.ok(url.protocol === base.protocol && url.origin === base.origin &&
      !url.username && !url.password && !url.hash, 'Unexpected OIDC endpoint URL');
    return url;
  }

  const tokenURL = endpoint(metadata.token_endpoint);
  return { issuer: metadata.issuer, jwks: await getJSON(endpoint(metadata.jwks_uri)), tokenURL };
}

export function oidcCredentials(issuer) {
  const local = issuer === localIssuer;
  const credentials = {
    username: process.env.OAUTH_USERNAME || (local ? 'lab5-test' : ''),
    password: process.env.OAUTH_PASSWORD || (local ? 'lab5-local-password' : ''),
    clientId: process.env.OAUTH_CLIENT_ID || (local ? 'lab5-postman' : ''),
    clientSecret: process.env.OAUTH_CLIENT_SECRET || (local ? 'lab5-local-client' : ''),
  };
  assert.ok(Object.values(credentials).every(Boolean), 'Configure the OAUTH_* test credentials');
  return credentials;
}
