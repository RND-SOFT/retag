require 'tempfile'
require 'json'

module Retag
  class Image

    include Utils
    attr_reader :full, :image, :tag, :api

    def initialize(image, tag, suffix: nil, api: nil)
      @image = image
      @tag = tag
      @tag = "#{@tag}-#{suffix}" if suffix.present?
      @full = "#{@image}:#{@tag}"
      @api = api
    end

    def retag!(newtag = tag, newproject: nil)
      uri = ::URI.parse("https://#{image}")
      repo = uri.path
      repo[0..0] = ''
      project, *center, registry = repo.split('/')
      uri.path = ''
      newrepo = repo
      newrepo = repo.sub("#{project}/", "#{newproject}/") if newproject

      content_type = 'application/vnd.docker.distribution.manifest.v2+json'

      Tempfile.create('manifest') do |file|
        manifest = JSON.parse(cmd!("curl -s -u '#{dockerauth(uri.host)}' -H 'Accept: #{content_type}' '#{uri}/v2/#{repo}/manifests/#{tag}' -o -", capture: true).strip)
        raise manifest.inspect unless manifest.dig('layers') || manifest.dig('config') || manifest.dig('manifests')

        file.write(manifest.to_json)
        file.flush

        if newtag.to_s.strip != tag.to_s.strip
          result = cmd!("curl -s -u '#{dockerauth(uri.host)}' -H 'Content-Type: #{content_type}' -H 'Accept: #{content_type}' -X PUT --data-binary @#{file.path} '#{uri}/v2/#{repo}/manifests/#{newtag}' -o -", capture: true).strip
          raise result unless result.empty?
        end

        if newrepo != repo
          if api == 'harbor'
            result = cmd!("curl -s -u '#{dockerauth(uri.host)}' -X POST '#{uri}/api/v2.0/projects/#{newproject}/repositories/#{registry}/artifacts?from=#{repo}:#{newtag}' -o -", capture: true).strip
          else
            raise "Unable to promote image #{repo} -> #{newrepo} with #{api.inspect} api: Unimplemented"
          end
        end

        raise result unless result.empty?
      end

      newuri = uri.dup
      newuri.path = "/#{newrepo}"
      Image.new(newuri.hostname + newuri.path, newtag)
    end

  end
end

