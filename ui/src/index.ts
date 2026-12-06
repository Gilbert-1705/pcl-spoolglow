import { defineModule } from '@prusa/connect-ui/slots';

import { holdHost } from './host';
import { StripsSettings } from './strips-settings';
import './styles.css';

export default defineModule((host) => {
  holdHost(host);

  host.register.settings('strips', StripsSettings);
});
