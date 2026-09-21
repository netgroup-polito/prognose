import React from 'react';
import { Portal } from '@mantine/core';
import Toast from './Toast';
import classes from './Toast.module.css';

const DEFAULT_VISIBLE_MILLISECONDS = 5000;

/**
 * Short confirmation shown in the bottom right corner after an action, closing by itself.
 * Renders nothing while there is no message.
 * @param {Object} props
 * @param {string} [props.message] - Text to show; empty hides the toast
 * @param {string} [props.severity] - 'success', 'info', 'warning' or 'error'
 * @param {Function} props.onClose - Called once the toast has gone
 * @param {number} [props.visibleMilliseconds] - How long the toast stays before it fades out
 * @returns {JSX.Element|null} The toast
 */
const StatusToast = ({ message, severity = 'success', onClose, visibleMilliseconds = DEFAULT_VISIBLE_MILLISECONDS }) => {
  if (!message) {
    return null;
  }

  return (
    <Portal>
      <Toast
        key={message}
        message={message}
        severity={severity}
        visibleMilliseconds={visibleMilliseconds}
        onDismissed={onClose}
        className={classes.toast}
      />
    </Portal>
  );
};

export default StatusToast;
