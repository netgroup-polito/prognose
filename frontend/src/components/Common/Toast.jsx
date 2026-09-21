import React, { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Notification, Transition } from '@mantine/core';
import { IconAlertTriangle, IconCheck, IconInfoCircle, IconX } from '@tabler/icons-react';

const FADE_MILLISECONDS = 180;

const SEVERITY_STYLES = {
  success: { color: 'teal', Icon: IconCheck },
  info: { color: 'blue', Icon: IconInfoCircle },
  warning: { color: 'yellow', Icon: IconAlertTriangle },
  error: { color: 'red', Icon: IconX }
};

/**
 * One message that fades in, stays for a while and fades out again, either on its own or
 * when it is closed. The parent is told once the message has faded out.
 * @param {Object} props
 * @param {string} props.message - The text to show
 * @param {string} [props.severity] - 'success', 'info', 'warning' or 'error'
 * @param {number} props.visibleMilliseconds - How long the message stays before it fades out
 * @param {Function} props.onDismissed - Called after the message has faded out
 * @param {string} [props.className] - Class placing the message on the screen
 * @returns {JSX.Element} The message
 */
const Toast = ({ message, severity = 'info', visibleMilliseconds, onDismissed, className }) => {
  const { t } = useTranslation();
  const [isShowing, setIsShowing] = useState(true);
  const latestOnDismissed = useRef(onDismissed);
  latestOnDismissed.current = onDismissed;

  useEffect(() => {
    const timer = setTimeout(() => setIsShowing(false), visibleMilliseconds);
    return () => clearTimeout(timer);
  }, [visibleMilliseconds]);

  const { color, Icon } = SEVERITY_STYLES[severity] || SEVERITY_STYLES.info;

  return (
    <Transition
      mounted={isShowing}
      transition="fade"
      duration={FADE_MILLISECONDS}
      exitDuration={FADE_MILLISECONDS}
      onExited={() => latestOnDismissed.current()}
    >
      {(transitionStyle) => (
        <Notification
          role="status"
          color={color}
          icon={<Icon size={18} />}
          withBorder
          onClose={() => setIsShowing(false)}
          closeButtonProps={{ 'aria-label': t('common.close') }}
          className={className}
          style={transitionStyle}
        >
          {message}
        </Notification>
      )}
    </Transition>
  );
};

export default Toast;
