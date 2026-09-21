import '@testing-library/jest-dom';

// src/config/keycloak.js builds a Keycloak client the moment it is imported, and keycloak-js
// throws if the configuration has no url. Anything that reaches authService therefore fails to
// load under test, whatever it was actually testing — which is why apiCore.test.js could not
// run at all. Setting window.ENV before the modules load gives it something valid; the values
// are never used, because no test makes a request.
window.ENV = {
  KEYCLOAK_URL: 'http://localhost:8180',
  KEYCLOAK_REALM: 'test',
  KEYCLOAK_CLIENT_ID: 'test',
  API_URL: 'http://localhost:8080/api'
};
