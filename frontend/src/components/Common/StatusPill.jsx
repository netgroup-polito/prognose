import React from 'react';
import { Badge } from '@mantine/core';
import classes from './StatusPill.module.css';

/**
 * Small pill naming a state, with a coloured dot and a soft background of the same colour.
 * The dot carries the colour, so the text stays readable in both light and dark mode.
 * @param {Object} props
 * @param {string} props.color - Mantine colour name, such as 'teal' or 'yellow'
 * @param {string} props.children - The state, written as a short phrase
 * @param {string} [props.size] - Mantine badge size
 * @returns {JSX.Element} The pill
 */
const StatusPill = ({ color, children, size = 'md' }) => (
  <Badge
    variant="default"
    color={color}
    size={size}
    radius="xl"
    className={classes.pill}
    style={{
      '--badge-color': 'var(--mantine-color-text)',
      '--pill-dot-color': `var(--mantine-color-${color}-filled)`
    }}
    leftSection={<span className={classes.dot} aria-hidden="true" />}
  >
    {children}
  </Badge>
);

export default StatusPill;
