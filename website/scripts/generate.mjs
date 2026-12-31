// SPDX-License-Identifier: MIT

// Writes what the pages show from this checkout, so a page cannot fall behind
// the code: the release, the example files, and the help of every command.
// Needs Go.

import {execFileSync} from 'node:child_process';
import {mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {dirname, join} from 'node:path';
import {fileURLToPath} from 'node:url';

const website = dirname(dirname(fileURLToPath(import.meta.url)));
const root = dirname(website);
const work = mkdtempSync(join(tmpdir(), 'vevse-website-'));
const binary = join(work, 'vevse');

const EXAMPLES = [
  'examples/station.json',
  'examples/session.txt',
  'examples/fleet.yml',
  'examples/car-park.yml',
  'examples/ci/session.sh',
  'examples/ci/github.yml',
  'examples/ci/gitlab-ci.yml',
  'rig/cars.yml',
];

const read = (path) => readFileSync(join(root, path), 'utf8');

/** The newest version with a section in the changelog. */
function release() {
  const [, version] = /^## \[v(\d+\.\d+\.\d+)\]/m.exec(read('CHANGELOG.md')) ?? [];
  if (!version) {
    throw new Error('CHANGELOG.md names no release');
  }
  return version;
}

function help(path) {
  const text = execFileSync(binary, [...path, '--help'], {
    encoding: 'utf8',
    env: {...process.env, NO_COLOR: '1', VEVSE_SERVER: ''},
  });
  return text
    .split('\n')
    .map((line) => line.trimEnd().replace(/^ {2}/, ''))
    .join('\n')
    .replace(/\n{3,}/g, '\n\n')
    .trim();
}

/** The names under COMMANDS in the help of a command. */
function subcommands(text) {
  const after = text.split(/^COMMANDS$/m)[1] ?? '';
  const [block] = after.split(/^[A-Z]+$/m);
  return [...block.matchAll(/^ {2}([a-z][\w-]*)/gm)]
    .map(([, name]) => name)
    .filter((name) => name !== 'help' && name !== 'completion');
}

function commandPages(path = []) {
  const text = help(path);
  const children = subcommands(text).flatMap((name) => commandPages([...path, name]));
  return [{path, text}, ...children];
}

function cliReference(commands) {
  const sections = commands.map(({path, text}) => {
    const name = ['vevse', ...path].join(' ');
    const level = '#'.repeat(Math.min(path.length, 2) + 2);
    return `${level} \`${name}\` {#${name.replaceAll(' ', '-')}}\n\n\`\`\`text\n${text}\n\`\`\`\n`;
  });
  return `---
title: Commands
description: Every command and flag of vevse, from its own help.
sidebar_position: 1
custom_edit_url: null
toc_max_heading_level: 4
---

# Commands

This page is the output of \`--help\` for each command. It is written when the
site is built, so it matches the code on \`main\`.

${sections.join('\n')}`;
}

try {
  execFileSync('go', ['build', '-o', binary, './cmd/vevse'], {cwd: root, stdio: 'inherit'});
  const commands = commandPages();
  if (commands.length < 20) {
    throw new Error(`only ${commands.length} commands found: did the help change?`);
  }
  const data = join(website, 'src', 'data');
  mkdirSync(data, {recursive: true});
  writeFileSync(
    join(data, 'repository.json'),
    JSON.stringify({
      release: release(),
      examples: Object.fromEntries(EXAMPLES.map((path) => [path, read(path)])),
    }),
  );
  writeFileSync(join(website, 'docs', 'reference', 'cli.md'), cliReference(commands));
} finally {
  rmSync(work, {recursive: true, force: true});
}
