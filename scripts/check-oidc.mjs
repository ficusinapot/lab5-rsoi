import assert from 'node:assert/strict';
import { createPublicKey, randomUUID, verify } from 'node:crypto';
import { discoverOIDC, localIssuer, oidcCredentials } from './oidc-discovery.mjs';

const audience = 'https://hotels-booking.lab5/api';
const { issuer, jwks: { keys }, tokenURL } = await discoverOIDC(process.env.IDENTITY_PROVIDER_URL || localIssuer);
const { username, password, clientId, clientSecret } = oidcCredentials(issuer);

async function requestToken(userPassword, secret) {
  const response = await fetch(tokenURL, {
    method: 'POST',
    body: new URLSearchParams({
      grant_type: 'password',
      scope: 'openid profile email',
      username,
      password: userPassword,
      client_id: clientId,
      client_secret: secret,
    }),
    redirect: 'error',
    signal: AbortSignal.timeout(10_000),
  });
  return { status: response.status, body: await response.json() };
}

const token = await requestToken(password, clientSecret);
assert.equal(token.status, 200, 'OIDC provider rejected the test credentials');
assert.ok(/^Bearer$/i.test(token.body.token_type), 'Expected a Bearer access token');
const parts = token.body.access_token?.split('.');
assert.ok(parts?.length === 3 && parts.every(Boolean), 'Expected a signed JWT access token');
const [header, payload, signature] = parts;
const { alg, kid } = JSON.parse(Buffer.from(header, 'base64url'));
assert.ok(alg === 'RS256' && typeof kid === 'string' && kid.length > 0, 'Expected RS256 and a key ID');
const jwk = keys.find((key) => key.kid === kid && key.kty === 'RSA');
assert.ok(jwk, 'No matching RSA key in JWKS');
assert.ok(verify('RSA-SHA256', Buffer.from(`${header}.${payload}`),
  createPublicKey({ key: jwk, format: 'jwk' }), Buffer.from(signature, 'base64url')), 'Invalid JWT signature');

const claims = JSON.parse(Buffer.from(payload, 'base64url'));
const audiences = Array.isArray(claims.aud) ? claims.aud : [claims.aud];
assert.ok(claims.iss === issuer, 'Unexpected access token issuer');
assert.ok(audiences.includes(audience), 'Unexpected access token audience');
assert.ok(Number.isInteger(claims.exp) && claims.exp > Date.now() / 1000, 'Access token has expired or lacks exp');

for (const [label, invalidPassword, secret] of [
  ['wrong password', randomUUID(), clientSecret],
  ['wrong client secret', password, randomUUID()],
]) {
  const rejected = await requestToken(invalidPassword, secret);
  assert.ok([400, 401, 403].includes(rejected.status) && rejected.body.error && !rejected.body.access_token,
    `OIDC provider did not reject the ${label}`);
}

console.log('OIDC provider password grant, JWT signature and claims, and invalid credentials verified');
