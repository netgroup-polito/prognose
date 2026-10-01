import React, { createContext, useReducer, useContext } from 'react';
import i18n from '../i18n';

const ERROR_ACTIONS = {
  ADD_ERROR: 'ADD_ERROR',
  REMOVE_ERROR: 'REMOVE_ERROR',
  CLEAR_ERRORS: 'CLEAR_ERRORS',
};

const initialState = {
  errors: [],
};

const errorReducer = (state, action) => {
  switch (action.type) {
    case ERROR_ACTIONS.ADD_ERROR:
      return {
        ...state,
        errors: [...state.errors, { id: Date.now(), ...action.payload }],
      };
    case ERROR_ACTIONS.REMOVE_ERROR:
      return {
        ...state,
        errors: state.errors.filter(error => error.id !== action.payload),
      };
    case ERROR_ACTIONS.CLEAR_ERRORS:
      return {
        ...state,
        errors: [],
      };
    default:
      return state;
  }
};

export const ErrorContext = createContext();

export const ErrorProvider = ({ children }) => {
  const [state, dispatch] = useReducer(errorReducer, initialState);

  const addError = (error) => {
    const errorMessage = error.message || i18n.t('common.unableToCompleteOperation');

    let severity = 'error';
    if (error.status) {
      if (error.status >= 400 && error.status < 500) {
        severity = 'warning';
      } else if (error.status >= 500) {
        severity = 'error';
      }
    }

    dispatch({
      type: ERROR_ACTIONS.ADD_ERROR,
      payload: {
        message: errorMessage,
        severity,
        details: error.details || null,
        timestamp: new Date(),
      },
    });

    return error;
  };

  const removeError = (errorId) => {
    dispatch({
      type: ERROR_ACTIONS.REMOVE_ERROR,
      payload: errorId,
    });
  };

  const clearErrors = () => {
    dispatch({
      type: ERROR_ACTIONS.CLEAR_ERRORS,
    });
  };

  const handleApiError = (error, customMessage = null) => {
    console.error('API Error:', error);

    const errorObj = {
      message: customMessage || error.message || i18n.t('common.serverCommunicationFailed'),
      status: error.status || null,
      details: error.stack || null,
    };

    return addError(errorObj);
  };

  return (
    <ErrorContext.Provider
      value={{
        errors: state.errors,
        addError,
        removeError,
        clearErrors,
        handleApiError,
      }}
    >
      {children}
    </ErrorContext.Provider>
  );
};

export const useError = () => {
  const context = useContext(ErrorContext);
  if (!context) {
    throw new Error('useError must be used inside an ErrorProvider');
  }
  return context;
};