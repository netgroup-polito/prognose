import React from 'react';
import { useTranslation } from 'react-i18next';
import { ActionIcon, CopyButton, Tooltip } from '@mantine/core';
import { IconCheck, IconCopy } from '@tabler/icons-react';
import classes from './CopyBox.module.css';

const COPIED_FEEDBACK_MILLISECONDS = 2000;

/**
 * Box showing a value that people need to reuse elsewhere, such as an address or a command,
 * with a button that copies it.
 * @param {Object} props
 * @param {string} props.value - The value to show and copy
 * @param {string} props.copyLabel - Tooltip and label for the copy button
 * @param {string} props.copiedLabel - Tooltip shown right after copying
 * @param {string} [props.size] - Mantine font size for the value
 * @returns {JSX.Element} The box
 */
const CopyBox = ({ value, copyLabel, copiedLabel, size = 'sm' }) => {
  const { t } = useTranslation();

  return (
    <div className={classes.box}>
      <code className={classes.value} style={{ fontSize: `var(--mantine-font-size-${size})` }}>
        {value}
      </code>
      <CopyButton value={value} timeout={COPIED_FEEDBACK_MILLISECONDS}>
        {({ copied, copy }) => (
          <Tooltip label={copied ? copiedLabel || t('myBookings.copied') : copyLabel}>
            <ActionIcon
              variant="subtle"
              color={copied ? 'teal' : 'gray'}
              aria-label={copyLabel}
              onClick={copy}
              className={classes.button}
            >
              {copied ? <IconCheck size={16} /> : <IconCopy size={16} />}
            </ActionIcon>
          </Tooltip>
        )}
      </CopyButton>
    </div>
  );
};

export default CopyBox;
