// SPDX-License-Identifier: MIT

import type {ReactNode} from 'react';
import CodeBlock from '@theme/CodeBlock';
import {examples, release, REPO, type ExampleFile} from './data';

const LANGUAGES: Record<string, string> = {
  json: 'json',
  yml: 'yaml',
  sh: 'bash',
  txt: 'text',
};

/** A file of the repository, as it is on main. */
export function Example({file}: {file: ExampleFile}): ReactNode {
  return (
    <>
      <CodeBlock language={LANGUAGES[file.split('.').pop() ?? '']} title={file}>
        {examples[file]}
      </CodeBlock>
      <p>
        <a href={`${REPO}/blob/main/${file}`}>This file on GitHub</a>
      </p>
    </>
  );
}

/** A code block in which RELEASE stands for the newest release. */
export function Code({language = 'bash', title, children}: {
  language?: string;
  title?: string;
  children: string;
}): ReactNode {
  return (
    <CodeBlock language={language} title={title}>
      {children.replaceAll('RELEASE', release)}
    </CodeBlock>
  );
}
