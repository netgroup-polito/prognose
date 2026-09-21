/**
 * How people reach each kind of resource once their booking has started.
 *
 * These live in the frontend only until the backend can store them per resource type
 * (see backend-next-steps.md). Placeholders in double braces are filled from the resource
 * specifications and the booking: {{address}}, {{login}}, {{port}} and {{vlan}}.
 */

export const CONNECTION_TEMPLATES = {
  server: {
    command: 'ssh {{login}}@{{address}}'
  },
  'switch port': {
    messageKey: 'myBookings.switchPortInstructions'
  }
};

const DEFAULT_SERVER_LOGIN = 'root';

/**
 * Reads the user name every provisioned server accepts SSH logins for.
 * Set SERVER_LOGIN in window.ENV at deploy time, or REACT_APP_SERVER_LOGIN in development.
 * @returns {string} The login name
 */
export const getServerLogin = () =>
  (window.ENV && window.ENV.SERVER_LOGIN) || import.meta.env.REACT_APP_SERVER_LOGIN || DEFAULT_SERVER_LOGIN;
