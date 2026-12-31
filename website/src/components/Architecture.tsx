// SPDX-License-Identifier: MIT

import type {ReactNode} from 'react';
import styles from './Architecture.module.css';

function Box({title, text}: {title: string; text: string}): ReactNode {
  return (
    <div className={styles.box}>
      <strong>{title}</strong>
      <span>{text}</span>
    </div>
  );
}

function Arrow({label}: {label: string}): ReactNode {
  return (
    <div className={styles.arrow}>
      <b aria-hidden="true">→</b>
      {label}
    </div>
  );
}

/** Who does what, from your command to your CSMS. */
export default function Architecture(): ReactNode {
  return (
    <figure className={styles.diagram}>
      <div className={styles.flow}>
        <Box title="You" text="A command, a script, the screen, a CI job or your own program" />
        <Arrow label="gRPC" />
        <div className={styles.group}>
          <strong>vevse serve</strong>
          <span>One container for each station. Each one has:</span>
          <div className={styles.inside}>
            <Box title="Simulated hardware" text="The car, the cable, the power board, the card reader" />
            <Box title="EVerest" text="The charging logic of a real charger, without changes" />
            <Box title="libocpp" text="The OCPP part of EVerest: 1.6, 2.0.1 and 2.1" />
            <Box title="Relay" text="Cuts the network when you ask for it" />
          </div>
        </div>
        <Arrow label="OCPP-J" />
        <Box title="Your CSMS" text="It sees charging stations, and needs no change" />
      </div>
      <figcaption className={styles.caption}>
        You say what happens in the physical world. EVerest decides which OCPP messages follow.
      </figcaption>
    </figure>
  );
}
