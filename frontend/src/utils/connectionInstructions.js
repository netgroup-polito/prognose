/**
 * Builds the instructions shown to someone whose booking is in progress.
 */
import { CONNECTION_TEMPLATES, getServerLogin } from '../config/connectionTemplates';

const fillPlaceholders = (template, values) =>
  template.replace(/\{\{(\w+)\}\}/g, (placeholder, name) => values[name] || placeholder);

const readVlanFromBooking = (booking) => {
  try {
    const parameters = JSON.parse(booking.customParameters || '{}');
    return parameters.vlan_id || parameters.vlan || parameters.VLAN || null;
  } catch (error) {
    return null;
  }
};

/**
 * Builds the connection instructions for a booking.
 * @param {Object} input - Everything the instructions depend on
 * @param {Object} input.booking - The booking in progress
 * @param {string} input.typeName - The name of the booked resource's type
 * @param {Object} input.specs - The resource specifications, as returned by parseSpecs
 * @returns {{command: string|null, messageKey: string|null, values: Object}|null}
 *   A command to copy or a message to show, with the values used; null when there is no template
 */
export const buildConnectionInstructions = ({ booking, typeName, specs }) => {
  const template = CONNECTION_TEMPLATES[(typeName || '').trim().toLowerCase()];
  if (!template) return null;

  const values = {
    address: (specs.values.address || [])[0] || null,
    login: getServerLogin(),
    port: (specs.values.port || [])[0] || null,
    vlan: readVlanFromBooking(booking) || (specs.values.vlan || [])[0] || null
  };

  if (template.command) {
    if (!values.address) return { command: null, messageKey: 'myBookings.missingAddress', values };
    return { command: fillPlaceholders(template.command, values), messageKey: null, values };
  }
  return { command: null, messageKey: template.messageKey, values };
};
