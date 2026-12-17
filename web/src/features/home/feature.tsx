import type { FeatureModule } from '../../app/features';
import { HomePage } from './HomePage';

const feature: FeatureModule = {
  pages: [{ area: 'app', path: '/', Component: HomePage }],
};

export default feature;
