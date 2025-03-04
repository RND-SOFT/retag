RSpec.describe Retag::Image do
  before do
    $dryrun = true
    $logger = ActiveSupport::TaggedLogging.new(Retag::Logger.new(IO::NULL))
  end

  context 'tag' do
    TAG_IMAGES = {
      'harbor.rnds.pro/dockerhub/gliderlabs/registrator:master'   => 'harbor.rnds.pro/dockerhub/gliderlabs/registrator:test-11',
      'harbor.rnds.pro/aggredator/consul:1.20.1'                  => 'harbor.rnds.pro/aggredator/consul:test-11',
      'harbor.rnds.pro/dockerhub/prom/node-exporter:v1.3.1'       => 'harbor.rnds.pro/dockerhub/prom/node-exporter:test-11',
      'harbor.rnds.pro/rnds/dante-proxy:custom-wl'                => 'harbor.rnds.pro/rnds/dante-proxy:test-11',
      'harbor.rnds.pro/rnds/signer-cpp:1.0-489e12ba-smolensk-csp' => 'harbor.rnds.pro/rnds/signer-cpp:test-11',
      'harbor.rnds.pro/aggredator/admin:1f86c981-qa'              => 'harbor.rnds.pro/aggredator/admin:test-11'
    }

    TAG_IMAGES.each do |(old, new)|
      context "retag #{old} to #{new}" do
        let(:old) { old }
        let(:new) { new }
        let(:old_repo) { old.split(':').first }
        let(:old_tag) { old.split(':').last }

        let(:new_repo) { new.split(':').first }
        let(:new_tag) { new.split(':').last }

        subject(:image) { Retag::Image.new(old_repo, old_tag) }

        it { is_expected.to have_attributes(full: old) }

        context 'retag!' do
          before do
            allow(image).to receive(:dockerauth).and_return('123123123')
            allow(image).to receive(:cmd!).and_return('')
            expect(image).to receive(:get_manifest).and_return({ layers: [] })
          end
          subject(:retag) { image.retag!(new_tag) }

          it { is_expected.to have_attributes(full: new) }
        end
      end
    end
  end

  context 'move' do
    MOVE_IMAGES = {
      'harbor.rnds.pro/dockerhub/gliderlabs/registrator:master'   => 'harbor.rnds.pro/aggrelease/dockerhub-gliderlabs-registrator:test-11',
      'harbor.rnds.pro/aggredator/consul:1.20.1'                  => 'harbor.rnds.pro/aggrelease/aggredator-consul:test-11',
      'harbor.rnds.pro/dockerhub/prom/node-exporter:v1.3.1'       => 'harbor.rnds.pro/aggrelease/dockerhub-prom-node-exporter:test-11',
      'harbor.rnds.pro/rnds/dante-proxy:custom-wl'                => 'harbor.rnds.pro/aggrelease/rnds-dante-proxy:test-11',
      'harbor.rnds.pro/rnds/signer-cpp:1.0-489e12ba-smolensk-csp' => 'harbor.rnds.pro/aggrelease/rnds-signer-cpp:test-11',
      'harbor.rnds.pro/aggredator/admin:1f86c981-qa'              => 'harbor.rnds.pro/aggrelease/aggredator-admin:test-11'
    }
    MOVE_REGISTRY = 'aggrelease'

    MOVE_IMAGES.each do |(old, new)|
      context "move registry #{old} to #{new}" do
        let(:old) { old }
        let(:new) { new }
        let(:old_repo) { old.split(':').first }
        let(:old_tag) { old.split(':').last }

        let(:new_repo) { new.split(':').first }
        let(:new_tag) { new.split(':').last }

        subject(:image) { Retag::Image.new(old_repo, old_tag, api: 'harbor') }

        it { is_expected.to have_attributes(full: old) }

        context 'retag!' do
          before do
            allow(image).to receive(:cmd!).and_return('')
            allow(image).to receive(:dockerauth).and_return('123123123')
            expect(image).to receive(:get_manifest).and_return({ layers: [] })
          end
          subject(:retag) { image.retag!(new_tag, newproject: MOVE_REGISTRY) }

          it { is_expected.to have_attributes(full: new) }
        end
      end
    end
  end
end

