module Retag
  class Service

    include Retag::Utils

    attr_reader :name, :config, :repo, :branch, :release

    def initialize(name, config, release)
      @name = name
      @config = config
      @repo = config['repo']
      @branch = config['branch']
      @release = release
    end

    def images
      @images ||= config['images'].map{|img| Retag::Image.new(img, revision, suffix: 'stable') }
    end

    def pull
      images.each(&:pull)
    end

    def push
      images.each(&:push)
    end

    def rm
      images.each(&:rm)
    end

    def release!(tag = release)
      images.each do |image|
        image.retag!(tag)
      end
    end

    def revision
      @revision ||= begin
        rev, _name = cmd!("git ls-remote #{repo} #{branch}", capture: true).split("\n").select{|line| line["heads/#{branch}"] }.first.split
        rev[0..7]
      end
    end


  end
end

