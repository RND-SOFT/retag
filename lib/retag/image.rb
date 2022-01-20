require 'tempfile'
require 'json'

module Retag
  class Image

    include Utils
    attr_reader :full, :image, :tag

    def initialize(image, tag, suffix: nil)
      @image = image
      @tag = tag
      @tag = "#{@tag}-#{suffix}" if suffix.present?
      @full = "#{@image}:#{@tag}"
    end

    def retag!(newtag = tag)
      uri = ::URI.parse("https://#{image}")
      repo = uri.path
      repo[0..0] = ''
      uri.path = ''

      content_type = 'application/vnd.docker.distribution.manifest.v2+json'

      Tempfile.create('manifest') do |file|
        manifest = JSON.parse(cmd!("curl -s -u '#{dockerauth(uri.host)}' -H 'Accept: #{content_type}' '#{uri}/v2/#{repo}/manifests/#{tag}' -o -", capture: true).strip)
        raise manifest.inspect unless manifest.dig('layers') || manifest.dig('config')

        file.write(manifest.to_json)
        file.flush
        result = cmd!("curl -s -u '#{dockerauth(uri.host)}' -H 'Content-Type: #{content_type}' -H 'Accept: #{content_type}' -X PUT --data-binary @#{file.path} '#{uri}/v2/#{repo}/manifests/#{newtag}' -o -", capture: true).strip
        raise result unless result.empty?
      end

      Image.new(image, newtag)
    end

    def pull(img = full)
      cmd!("docker pull -q #{img}")
    end

    def push(img = full)
      cmd!("docker push -q #{img}")
    end

    def rm(img = full)
      cmd!("docker rmi #{img}")
    end

  end
end

