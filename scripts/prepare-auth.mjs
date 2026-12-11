import assert from 'node:assert/strict';
import { createPrivateKey, createPublicKey, generateKeyPairSync, randomUUID } from 'node:crypto';
import { chmod, mkdir, readFile, writeFile } from 'node:fs/promises';

import { discoverOIDC, localIssuer } from './oidc-discovery.mjs';

const { issuer, jwks, tokenURL } = await discoverOIDC(process.env.IDENTITY_PROVIDER_URL || localIssuer);
assert.ok(jwks.keys?.some(key => key.kty === 'RSA' && key.kid && key.n && key.e), 'OIDC provider JWKS has no RSA keys');

await mkdir('.auth', { recursive: true, mode: 0o700 });
await chmod('.auth', 0o700);
const keyFile = '.auth/recovery-key.json';
let recovery = process.env.GATEWAY_RECOVERY_KEY;
if (!recovery) {
  recovery = await readFile(keyFile, 'utf8').catch(error => {
    if (error.code !== 'ENOENT') throw error;
    const { privateKey } = generateKeyPairSync('ed25519');
    return JSON.stringify({ ...privateKey.export({ format: 'jwk' }), kid: randomUUID() });
  });
}
const key = JSON.parse(recovery);
assert.ok(key.kty === 'OKP' && key.crv === 'Ed25519' && key.kid, 'Expected an Ed25519 recovery JWK with kid');
const publicKey = createPublicKey(createPrivateKey({ key, format: 'jwk' })).export({ format: 'jwk' });
await writeFile(keyFile, recovery, { mode: 0o644 });
await chmod(keyFile, 0o644);
await writeFile('.auth/recovery-jwks.json', JSON.stringify({ keys: [{ ...publicKey, kid: key.kid, alg: 'EdDSA' }] }));
await writeFile('.auth/jwks.json', JSON.stringify(jwks));
await writeFile('.auth/issuer', issuer + '\n');
await writeFile('.auth/token-endpoint', tokenURL.href + '\n');
