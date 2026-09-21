import React from 'react';
import { useTranslation } from 'react-i18next';
import { Notification, Portal, Stack } from '@mantine/core';
import { useError } from '../../context/ErrorContext';
import Toast from './Toast';
import classes from './Toast.module.css';

const MAXIMUM_VISIBLE_ERRORS = 3;
const VISIBLE_MILLISECONDS = 8000;

const ErrorNotification = () => {
  const { t } = useTranslation();
  const { errors, removeError } = useError();
  const visibleErrors = errors.slice(0, MAXIMUM_VISIBLE_ERRORS);
  const hiddenErrorCount = errors.length - visibleErrors.length;

  if (errors.length === 0) {
    return null;
  }

  return (
    <Portal>
      <Stack gap="xs" className={classes.toastStack}>
        {visibleErrors.map((error) => (
          <Toast
            key={error.id}
            message={error.message}
            severity={error.severity || 'error'}
            visibleMilliseconds={VISIBLE_MILLISECONDS}
            onDismissed={() => removeError(error.id)}
          />
        ))}
        {hiddenErrorCount > 0 && (
          <Notification color="blue" withBorder withCloseButton={false}>
            {t('errors.moreErrorsNotDisplayed', { count: hiddenErrorCount })}
          </Notification>
        )}
      </Stack>
    </Portal>
  );
};

export default ErrorNotification;
