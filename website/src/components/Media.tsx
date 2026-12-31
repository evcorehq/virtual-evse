// SPDX-License-Identifier: MIT

import type {ReactNode} from 'react';
import useBaseUrl from '@docusaurus/useBaseUrl';
import styles from './Media.module.css';

export function Window({title, children}: {title: string; children: ReactNode}): ReactNode {
  return (
    <div className={styles.window}>
      <div className={styles.bar} aria-hidden="true">
        <span className={styles.dot} />
        <span className={styles.dot} />
        <span className={styles.dot} />
        <span className={styles.title}>{title}</span>
      </div>
      {children}
    </div>
  );
}

function Figure({title, caption, children}: {
  title: string;
  caption?: ReactNode;
  children: ReactNode;
}): ReactNode {
  return (
    <figure className={styles.figure}>
      <Window title={title}>{children}</Window>
      {caption && <figcaption className={styles.caption}>{caption}</figcaption>}
    </figure>
  );
}

interface MediaProps {
  /** The name of the file, without the extension. */
  name: string;
  title: string;
  /** What the picture or the video shows, for people who do not see it. */
  alt: string;
  caption?: ReactNode;
  /** In the first view of the page, so it must not wait. */
  first?: boolean;
}

/** A recording of docs/recordings. It has no sound, and starts on request. */
export function Recording({name, title, alt, caption, first = false}: MediaProps): ReactNode {
  // React does not know this attribute of a video yet.
  const lazy = first ? {} : {loading: 'lazy'};
  return (
    <Figure title={title} caption={caption}>
      <video
        className={styles.media}
        controls
        muted
        playsInline
        preload="none"
        width={1600}
        height={900}
        poster={useBaseUrl(`/video/${name}.webp`)}
        src={useBaseUrl(`/video/${name}.mp4`)}
        aria-label={alt}
        {...lazy}
      />
    </Figure>
  );
}

/** A picture of `vevse tui`. */
export function Screen({name, title, alt, caption}: MediaProps): ReactNode {
  return (
    <Figure title={title} caption={caption}>
      <img
        className={styles.media}
        src={useBaseUrl(`/img/tui/${name}.webp`)}
        alt={alt}
        width={1600}
        height={900}
        loading="lazy"
      />
    </Figure>
  );
}
