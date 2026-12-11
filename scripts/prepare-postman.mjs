import { readFile } from 'node:fs/promises';
import { oidcCredentials } from './oidc-discovery.mjs';

const read = path => readFile(path, 'utf8');
const issuer = (await read('.auth/issuer')).trim();
const config = {
  serviceUrl: (process.env.GATEWAY_URL || 'http://127.0.0.1:8080').replace(/\/$/, ''),
  tokenUrl: (await read('.auth/token-endpoint')).trim(),
  ...oidcCredentials(issuer),
};
const environment = JSON.parse(await read('v2/postman/environment.json'));
for (const variable of environment.values) {
  variable.value = config[variable.key];
}
console.log(JSON.stringify(environment));
