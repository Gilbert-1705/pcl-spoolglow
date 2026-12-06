import { defineModule } from '@prusa/connect-ui/slots';

import { holdHost } from './host';
import { PrinterCard } from './printer-card';
import { StripsSettings } from './strips-settings';
import './styles.css';

export default defineModule((host) => {
  holdHost(host);

  host.register.deviceInfoSection('spool-lights', PrinterCard);
  host.register.settings('strips', StripsSettings);
});
