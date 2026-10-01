import { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import { useError } from '../context/ErrorContext';

/**
 * Runs API calls and shows their failures, which is the only place failures are shown.
 * @returns {{withErrorHandling: Function, notifyFormError: Function, handleApiError: Function}}
 */
const useApiError = () => {
  const { t } = useTranslation();
  const { addError, handleApiError } = useError();

  const withErrorHandling = useCallback(
    async (apiCall, options = {}) => {
      const {
        errorMessage = t('common.unableToCompleteOperation'),
        showError = true,
        rethrowError = false,
      } = options;

      try {
        return await apiCall();
      } catch (error) {
        console.error('API Error:', error);

        if (showError) {
          const customizedError = new Error(
            error.message || errorMessage
          );
          customizedError.status = error.status;
          customizedError.details = error.details;

          handleApiError(customizedError);
        }

        if (rethrowError) {
          throw error;
        }

        return undefined;
      }
    },
    [handleApiError, t]
  );

  const notifyFormError = useCallback(
    (message, field = null) => {
      const errorObj = {
        message,
        severity: 'warning',
        field,
      };
      addError(errorObj);
    },
    [addError]
  );

  return {
    withErrorHandling,
    notifyFormError,
    handleApiError,
  };
};

export default useApiError;