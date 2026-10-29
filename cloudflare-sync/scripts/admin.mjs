#!/usr/bin/env node

import { createInterface } from 'node:readline/promises';
import { stdin, stdout } from 'node:process';

const workerUrl = (process.env.SCHOOLTRACKER_WORKER_URL
  || 'https://schooltracker-go-wails-v3.pedroluisnfc.workers.dev').replace(/\/+$/, '');
const token = process.env.SCHOOLTRACKER_ADMIN_ID_TOKEN;
const [command, email] = process.argv.slice(2);

function usage() {
  console.log(`Usage:
  npm run admin -- list
  npm run admin -- suspend <email>
  npm run admin -- restore <email>
  npm run admin -- delete-data <email>
  npm run admin -- delete-account <email>

Set SCHOOLTRACKER_ADMIN_ID_TOKEN to a Google ID token for an active administrator.
Optionally set SCHOOLTRACKER_WORKER_URL to use a different Worker.`);
}

async function request(path, body = {}) {
  const response = await fetch(`${workerUrl}${path}`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'X-Auth-Token': token,
    },
    body: JSON.stringify(body),
  });
  const result = await response.json().catch(() => ({}));
  if (!response.ok || result.ok === false) {
    throw new Error(result.error || `Worker request failed (${response.status})`);
  }
  return result;
}

async function confirmEmail(target, action) {
  const readline = createInterface({ input: stdin, output: stdout });
  try {
    const entered = (await readline.question(
      `${action} ${target}. Type the email to confirm: `,
    )).trim().toLowerCase();
    if (entered !== target.toLowerCase()) {
      throw new Error('Confirmation did not match; no changes were made.');
    }
  } finally {
    readline.close();
  }
}

try {
  if (!command || command === '--help' || command === '-h') {
    usage();
    process.exitCode = command ? 0 : 1;
  } else if (!token) {
    throw new Error('Set SCHOOLTRACKER_ADMIN_ID_TOKEN before running admin commands.');
  } else if (command === 'list' && !email) {
    const { users = [] } = await request('/admin/users');
    if (users.length === 0) {
      console.log('No registered accounts found.');
    } else {
      console.table(users.map(({ email: userEmail, nombre, rol, creado, suspendido }) => ({
        email: userEmail,
        name: nombre,
        role: rol,
        created: creado,
        suspended: suspendido,
      })));
    }
  } else if (['suspend', 'restore', 'delete-data', 'delete-account'].includes(command) && email) {
    const target = email.trim().toLowerCase();
    if (!target.includes('@')) throw new Error('Provide a valid email address.');

    if (command === 'suspend' || command === 'restore') {
      const result = await request('/admin/suspend', {
        email: target,
        suspend: command === 'suspend',
      });
      console.log(`Account ${target} ${command === 'suspend' ? 'suspended' : 'restored'}.`);
      console.log(JSON.stringify(result));
    } else {
      const action = command === 'delete-account'
        ? 'Permanently delete the account and all its data for'
        : 'Delete all D1 data for';
      await confirmEmail(target, action);
      const result = command === 'delete-account'
        ? await request('/admin/delete-account', { email: target, confirmEmail: target })
        : await request('/admin/delete-data', { email: target });
      console.log(JSON.stringify(result, null, 2));
    }
  } else {
    usage();
    process.exitCode = 1;
  }
} catch (error) {
  console.error(`Admin command failed: ${error.message}`);
  process.exitCode = 1;
}
